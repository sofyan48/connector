package dynamicproxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/bodyguard"
	"github.com/sofyan48/connector/mod/dynamicproxy/dpcore"
	"github.com/sofyan48/connector/mod/dynamicproxy/errorpage"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/rewrite"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
	"github.com/sofyan48/connector/mod/plugins"
	"github.com/sofyan48/connector/mod/statistic"
	"github.com/sofyan48/connector/mod/websocketproxy"
)

// Check if the request URI matches any of the proxy endpoint
func (router *Router) getTargetProxyEndpointFromRequestURI(requestURI string) *ProxyEndpoint {
	var targetProxyEndpoint *ProxyEndpoint = nil
	router.ProxyEndpoints.Range(func(key, value interface{}) bool {
		rootname := key.(string)
		if strings.HasPrefix(requestURI, rootname) {
			thisProxyEndpoint := value.(*ProxyEndpoint)
			targetProxyEndpoint = thisProxyEndpoint
		}
		return true
	})

	return targetProxyEndpoint
}

// Get the proxy endpoint from hostname, which might includes checking of wildcard certificates
func (router *Router) GetProxyEndpointFromHostname(hostname string) *ProxyEndpoint {
	var targetSubdomainEndpoint *ProxyEndpoint = nil
	hostname = strings.ToLower(hostname)
	ep, ok := router.ProxyEndpoints.Load(hostname)
	if ok {
		//Exact hit
		targetSubdomainEndpoint = ep.(*ProxyEndpoint)
		if !targetSubdomainEndpoint.Disabled {
			return targetSubdomainEndpoint
		}
	}

	//No hit. Try with wildcard and alias
	matchProxyEndpoints := router.ProxyEndpoints.match(hostname)
	if len(matchProxyEndpoints) == 1 {
		return matchProxyEndpoints[0]
	} else if len(matchProxyEndpoints) > 1 {
		// More than one match, pick one that is:
		// 1. longer RootOrMatchingDomain (more specific)
		// 2. fewer wildcard characters (* and ?) (more specific)
		// 3. fallback to lexicographic order
		sort.SliceStable(matchProxyEndpoints, func(i, j int) bool {
			a := matchProxyEndpoints[i].RootOrMatchingDomain
			b := matchProxyEndpoints[j].RootOrMatchingDomain
			if len(a) != len(b) {
				return len(a) > len(b)
			}
			aw := strings.Count(a, "*") + strings.Count(a, "?")
			bw := strings.Count(b, "*") + strings.Count(b, "?")
			if aw != bw {
				return aw < bw
			}
			return a < b
		})
		return matchProxyEndpoints[0]
	}

	return targetSubdomainEndpoint
}

// Rewrite URL rewrite the prefix part of a virtual directory URL with /
// Only the path portion is normalized (collapsing duplicated slashes)
func (router *Router) rewriteURL(rooturl string, requestURL string) string {
	rewrittenURL := requestURL
	rewrittenURL = strings.TrimPrefix(rewrittenURL, strings.TrimSuffix(rooturl, "/"))

	path, query, hasQuery := strings.Cut(rewrittenURL, "?") //Fixed #1216
	if strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}

	if hasQuery {
		return path + "?" + query
	}
	return path
}

// upstreamHostSwap check if this loopback to one of the proxy rule in the system. If yes, do a shortcut target swap
// this prevents unnecessary external DNS lookup and connection, return true if swapped and request is already handled
// by the loopback handler. Only continue if return is false
func (h *ProxyHandler) upstreamHostSwap(w http.ResponseWriter, r *http.Request, selectedUpstream *loadbalance.Upstream, currentTarget *ProxyEndpoint) bool {
	upstreamHostname := selectedUpstream.OriginIpOrDomain
	if strings.Contains(upstreamHostname, ":") {
		upstreamHostname = strings.Split(upstreamHostname, ":")[0]
	}
	loopbackProxyEndpoint := h.Parent.GetProxyEndpointFromHostname(upstreamHostname)
	if loopbackProxyEndpoint != nil && loopbackProxyEndpoint != currentTarget {
		//This is a loopback request. Swap the target to the loopback target
		//h.Parent.Option.Logger.PrintAndLog("proxy", "Detected a loopback request to self. Swap the target to "+loopbackProxyEndpoint.RootOrMatchingDomain, nil)
		if loopbackProxyEndpoint.IsEnabled() {
			h.hostRequest(w, r, loopbackProxyEndpoint)
		} else {
			//Endpoint disabled, return 521
			serveProxyRequestError(w, 521, h.Parent, errorpage.ActionProxyError)
			h.Parent.logRequest(r, false, 521, "host-http", r.Host, upstreamHostname, currentTarget)
		}
		return true
	}
	return false
}

// Handle host request
func (h *ProxyHandler) hostRequest(w http.ResponseWriter, r *http.Request, target *ProxyEndpoint) {
	if h.endForwardingLoop(w, r, target) {
		return
	}
	r.Header.Set("X-Forwarded-Host", r.Host)
	r.Header.Set("X-Forwarded-Server", "connector-"+h.Parent.Option.HostUUID)

	/* Load balancing */
	selectedUpstream, err := h.Parent.loadBalancer.GetRequestUpstreamTarget(w, r, target.ActiveOrigins, target.LoadBalanceAlgorithm, target.UseStickySession, target.DisableAutoFallback)
	if err != nil {
		serveProxyRequestError(w, 521, h.Parent, errorpage.ActionProxyError)
		h.Parent.Option.Logger.PrintAndLog("proxy", "Failed to assign an upstream for this request", err)
		h.Parent.logRequest(r, false, 521, "subdomain-http", r.URL.Hostname(), r.Host, target)
		return
	}

	h.Parent.forwardWithFailover(w, r, target, selectedUpstream, func(upstream *loadbalance.Upstream, attempt *upstreamAttempt) {
		h.forwardHostRequest(w, r, target, upstream, attempt)
	})
}

// forwardHostRequest sends a host request to the upstream that was picked for it
func (h *ProxyHandler) forwardHostRequest(w http.ResponseWriter, r *http.Request, target *ProxyEndpoint, selectedUpstream *loadbalance.Upstream, attempt *upstreamAttempt) {
	reqHostname := r.Host

	/* Upstream Host Swap (use to detect loopback to self) */
	if h.upstreamHostSwap(w, r, selectedUpstream, target) {
		//Request handled by the loopback handler
		return
	}
	r = attempt.request(r)

	/* WebSocket automatic proxy */
	if isWebSocketRequest(r) {
		h.hostWebSocketRequest(w, r, target, selectedUpstream, attempt)
		return
	}

	if r.URL != nil {
		r.Host = r.URL.Host
	} else {
		//Fallback when the upstream proxy screw something up in the header
		r.URL, _ = url.Parse(reqHostname)
	}

	//Populate the user-defined headers with the values from the request
	headerRewriteOptions := GetDefaultHeaderRewriteRules()
	if target.HeaderRewriteRules != nil {
		headerRewriteOptions = target.HeaderRewriteRules
	}
	rewrittenUserDefinedHeaders := rewrite.PopulateRequestHeaderVariables(r, headerRewriteOptions.UserDefinedHeaders)

	//Build downstream and upstream header rules
	upstreamHeaders, downstreamHeaders := rewrite.SplitUpDownStreamHeaders(&rewrite.HeaderRewriteOptions{
		UserDefinedHeaders:           rewrittenUserDefinedHeaders,
		HSTSMaxAge:                   headerRewriteOptions.HSTSMaxAge,
		HSTSIncludeSubdomains:        target.ContainsWildcardName(true),
		EnablePermissionPolicyHeader: headerRewriteOptions.EnablePermissionPolicyHeader,
		PermissionPolicy:             headerRewriteOptions.PermissionPolicy,
	})

	//Handle the request reverse proxy
	rrr := &dpcore.ResponseRewriteRuleSet{
		ProxyDomain:                    selectedUpstream.OriginIpOrDomain,
		OriginalHost:                   reqHostname,
		UseTLS:                         selectedUpstream.RequireTLS,
		NoCache:                        h.Parent.Option.NoCache,
		PathPrefix:                     "",
		UpstreamHeaders:                upstreamHeaders,
		DownstreamHeaders:              downstreamHeaders,
		DisableChunkedTransferEncoding: target.DisableChunkedTransferEncoding,
		ForceHTTP11:                    target.ForceHTTP11,
		NoRemoveUserAgentHeader:        headerRewriteOptions.DisableUserAgentHeaderRemoval,
		HostHeaderOverwrite:            headerRewriteOptions.RequestHostOverwrite,
		NoRemoveHopByHop:               headerRewriteOptions.DisableHopByHopHeaderRemoval,
		AllowConnect:                   target.EnableConnectSupport,
		AllowUpgrade:                   target.EnableUpgradeForwarding,
		Version:                        target.parent.Option.HostVersion,
		DevelopmentMode:                target.parent.Option.DevelopmentMode,
		AltSvc:                         h.Parent.getAltSvcValue(),
		OnResponse:                     threatdetect.ResponseHook(r),
	}
	statusCode, err := selectedUpstream.ServeHTTP(w, r, rrr)
	if err != nil && attempt.failover(err) {
		return
	}

	if err != nil {
		h.Parent.serveHostError(w, r, target, reqHostname, selectedUpstream, err)
		return
	}

	h.Parent.logUpstreamResponse(r, statusCode, "host-http", reqHostname, selectedUpstream.OriginIpOrDomain, target, rrr)
}

// serveHostError answers a host request that got no response from its upstream
func (router *Router) serveHostError(w http.ResponseWriter, r *http.Request, target *ProxyEndpoint, reqHostname string, upstream *loadbalance.Upstream, err error) {
	var dnsError *net.DNSError
	statusCode := 521
	if errors.Is(err, bodyguard.ErrStalled) {
		statusCode = http.StatusRequestTimeout
		serveStalledRequest(w)
	} else if errors.As(err, &dnsError) {
		statusCode = http.StatusNotFound
		serveProxyRequestError(w, statusCode, router, errorpage.ActionHostError)
	} else if errors.Is(err, context.Canceled) {
		//Request canceled by client, usually due to manual refresh before page load
		statusCode = http.StatusRequestTimeout
		http.Error(w, "Request canceled", statusCode)
	} else {
		serveProxyRequestError(w, statusCode, router, errorpage.ActionProxyError)
	}
	router.logRequest(r, false, statusCode, "host-http", reqHostname, upstream.OriginIpOrDomain, target)
}

// hostWebSocketRequest proxies a host level WebSocket upgrade request via websocketproxy
func (h *ProxyHandler) hostWebSocketRequest(w http.ResponseWriter, r *http.Request, target *ProxyEndpoint, selectedUpstream *loadbalance.Upstream, attempt *upstreamAttempt) {
	if target.DisableWebSocket {
		http.Error(w, "WebSocket connections are disabled for this endpoint", http.StatusForbidden)
		return
	}
	//Handle WebSocket request. Forward the custom Upgrade header and rewrite origin
	r.Header.Set("Zr-Origin-Upgrade", "websocket")
	requestURL := r.URL.String()
	wsRedirectionEndpoint := selectedUpstream.OriginIpOrDomain
	if wsRedirectionEndpoint[len(wsRedirectionEndpoint)-1:] != "/" {
		//Append / to the end of the redirection endpoint if not exists
		wsRedirectionEndpoint = wsRedirectionEndpoint + "/"
	}
	if len(requestURL) > 0 && requestURL[:1] == "/" {
		//Remove starting / from request URL if exists
		requestURL = requestURL[1:]
	}
	u, _ := url.Parse("ws://" + wsRedirectionEndpoint + requestURL)
	if selectedUpstream.RequireTLS {
		u, _ = url.Parse("wss://" + wsRedirectionEndpoint + requestURL)
	}
	logRequest := sync.OnceFunc(func() {
		h.Parent.logRequest(r, true, 101, "host-websocket", r.Host, selectedUpstream.OriginIpOrDomain, target)
	})

	if target.HeaderRewriteRules == nil {
		target.HeaderRewriteRules = GetDefaultHeaderRewriteRules()
	}

	wspHandler := websocketproxy.NewProxy(u, websocketproxy.Options{
		SkipTLSValidation:              selectedUpstream.SkipCertValidations,
		SkipOriginCheck:                selectedUpstream.SkipWebSocketOriginCheck,
		CopyAllHeaders:                 target.EnableWebsocketCustomHeaders,
		UserDefinedHeaders:             target.HeaderRewriteRules.UserDefinedHeaders,
		Logger:                         h.Parent.Option.Logger,
		Timeout:                        target.WebsocketTimeout,
		EnableTimeoutRefreshOnActivity: target.EnableTimeoutRefreshOnActivity,
		RawByteForwarding:              target.EnableWebsocketRawForwarding,
		OnDial: func(err error) bool {
			if err != nil && attempt.failover(err) {
				return true
			}
			logRequest() //Now, as the connection can stay open for long
			return false
		},
	})
	wspHandler.ServeHTTP(w, r)
	if !attempt.failedOver() {
		logRequest()
	}
}

// Handle vdir type request
func (h *ProxyHandler) vdirRequest(w http.ResponseWriter, r *http.Request, target *VirtualDirectoryEndpoint) {
	if target.BlockAccess {
		//Virtual directory set to block access. Respond with error page instead of proxying
		statusCode := target.GetBlockStatusCode()
		h.Parent.errorPages().ServeErrorPage(w, errorpage.ActionVdirBlock, statusCode)
		h.Parent.logRequest(r, false, statusCode, "vdir-block", r.Host, "", target.parent)
		return
	}

	if h.endForwardingLoop(w, r, target.parent) {
		return
	}

	rewriteURL := h.Parent.rewriteURL(target.MatchingPath, r.RequestURI)
	r.URL, _ = url.Parse(rewriteURL)
	r.Header.Set("X-Forwarded-Host", r.Host)
	r.Header.Set("X-Forwarded-Server", "connector-"+h.Parent.Option.HostUUID)

	if isWebSocketRequest(r) {
		if target.parent.DisableWebSocket {
			http.Error(w, "WebSocket connections are disabled for this endpoint", http.StatusForbidden)
			return
		}
		//Handle WebSocket request. Forward the custom Upgrade header and rewrite origin
		r.Header.Set("Zr-Origin-Upgrade", "websocket")
		wsRedirectionEndpoint := target.Domain
		if wsRedirectionEndpoint[len(wsRedirectionEndpoint)-1:] != "/" {
			wsRedirectionEndpoint = wsRedirectionEndpoint + "/"
		}
		u, _ := url.Parse("ws://" + wsRedirectionEndpoint + r.URL.String())
		if target.RequireTLS {
			u, _ = url.Parse("wss://" + wsRedirectionEndpoint + r.URL.String())
		}

		if target.parent.HeaderRewriteRules == nil {
			target.parent.HeaderRewriteRules = GetDefaultHeaderRewriteRules()
		}

		h.Parent.logRequest(r, true, 101, "vdir-websocket", r.Host, target.Domain, target.parent)
		wspHandler := websocketproxy.NewProxy(u, websocketproxy.Options{
			SkipTLSValidation:              target.SkipCertValidations,
			SkipOriginCheck:                true,                                       //You should not use websocket via virtual directory. But keep this to true for compatibility
			CopyAllHeaders:                 target.parent.EnableWebsocketCustomHeaders, //Left this as default to prevent nginx user setting / as vdir
			UserDefinedHeaders:             target.parent.HeaderRewriteRules.UserDefinedHeaders,
			Logger:                         h.Parent.Option.Logger,
			Timeout:                        target.parent.WebsocketTimeout,
			EnableTimeoutRefreshOnActivity: target.parent.EnableTimeoutRefreshOnActivity,
			RawByteForwarding:              target.parent.EnableWebsocketRawForwarding,
		})
		wspHandler.ServeHTTP(w, r)
		return
	}

	reqHostname := r.Host
	if r.URL != nil {
		r.Host = r.URL.Host
	} else {
		//Fallback when the upstream proxy screw something up in the header
		r.URL, _ = url.Parse(reqHostname)
	}

	//Populate the user-defined headers with the values from the request
	headerRewriteOptions := GetDefaultHeaderRewriteRules()
	if target.parent.HeaderRewriteRules != nil {
		headerRewriteOptions = target.parent.HeaderRewriteRules
	}

	rewrittenUserDefinedHeaders := rewrite.PopulateRequestHeaderVariables(r, headerRewriteOptions.UserDefinedHeaders)

	//Build downstream and upstream header rules, use the parent (subdomain) endpoint's headers
	upstreamHeaders, downstreamHeaders := rewrite.SplitUpDownStreamHeaders(&rewrite.HeaderRewriteOptions{
		UserDefinedHeaders:           rewrittenUserDefinedHeaders,
		HSTSMaxAge:                   headerRewriteOptions.HSTSMaxAge,
		HSTSIncludeSubdomains:        target.parent.ContainsWildcardName(true),
		EnablePermissionPolicyHeader: headerRewriteOptions.EnablePermissionPolicyHeader,
		PermissionPolicy:             headerRewriteOptions.PermissionPolicy,
	})

	//Handle the virtual directory reverse proxy request
	rrr := &dpcore.ResponseRewriteRuleSet{
		ProxyDomain:                    target.Domain,
		OriginalHost:                   reqHostname,
		UseTLS:                         target.RequireTLS,
		NoCache:                        target.parent.parent.Option.NoCache,
		PathPrefix:                     target.MatchingPath,
		UpstreamHeaders:                upstreamHeaders,
		DownstreamHeaders:              downstreamHeaders,
		DisableChunkedTransferEncoding: target.parent.DisableChunkedTransferEncoding,
		ForceHTTP11:                    target.parent.ForceHTTP11,
		NoRemoveUserAgentHeader:        headerRewriteOptions.DisableUserAgentHeaderRemoval,
		HostHeaderOverwrite:            headerRewriteOptions.RequestHostOverwrite,
		NoRemoveHopByHop:               headerRewriteOptions.DisableHopByHopHeaderRemoval,
		AllowUpgrade:                   target.parent.EnableUpgradeForwarding,
		Version:                        target.parent.parent.Option.HostVersion,
		DevelopmentMode:                target.parent.parent.Option.DevelopmentMode,
		AltSvc:                         h.Parent.getAltSvcValue(),
		OnResponse:                     threatdetect.ResponseHook(r),
	}
	statusCode, err := target.proxy.ServeHTTP(w, r, rrr)

	var dnsError *net.DNSError
	if err != nil {
		if errors.Is(err, bodyguard.ErrStalled) {
			serveStalledRequest(w)
			h.Parent.logRequest(r, false, http.StatusRequestTimeout, "vdir-http", reqHostname, target.Domain, target.parent)
		} else if errors.As(err, &dnsError) {
			serveProxyRequestError(w, 404, h.Parent, errorpage.ActionHostError)
			//log.Println(err.Error())
			h.Parent.logRequest(r, false, 404, "vdir-http", reqHostname, target.Domain, target.parent)
		} else {
			serveProxyRequestError(w, 521, h.Parent, errorpage.ActionProxyError)
			//log.Println(err.Error())
			h.Parent.logRequest(r, false, 521, "vdir-http", reqHostname, target.Domain, target.parent)
		}
		return
	}
	h.Parent.logUpstreamResponse(r, statusCode, "vdir-http", reqHostname, target.Domain, target.parent, rrr)

}

// Check if a request should be written to the request log. succ follows the statistic
// definition: true if the response is generated by the upstream, false if the request
// is rejected or failed in Connector (e.g. blocked by access rules, rate limit or auth)
func (ep *ProxyEndpoint) shouldLogRequest(succ bool) bool {
	if ep.DisableLogging {
		return false
	}
	if succ {
		return !ep.DisableSuccRequestLogging
	}
	return !ep.DisableErrorRequestLogging
}

// Check if a request should be recorded by the statistic collector, see shouldLogRequest for succ
func (ep *ProxyEndpoint) shouldCollectStatistic(succ bool) bool {
	if ep.DisableStatisticCollection {
		return false
	}
	if succ {
		return !ep.DisableSuccStatistic
	}
	return !ep.DisableErrorStatistic
}

// Forward types of requests that are rejected by Connector's own rules instead of being served by an upstream
var blockedForwardTypes = map[string]bool{
	"blacklist":        true, //Access rule blacklist
	"whitelist":        true, //Access rule whitelist
	"ratelimit":        true, //Rate limit exceeded
	"exploit-blocked":  true, //Exploit detection
	"scan-blocked":     true, //Scan protection
	"captcha-required": true, //Captcha challenge not passed
	"mtls-blocked":     true, //Client certificate rejected
	"plugin-deny":      true, //Dynamic capture plugin denied the request
	"vdir-block":       true, //Virtual directory set to block access
	"root-no_resp":     true, //Unknown host dropped by the default site
	"root-teapot":      true, //Unknown host rejected by the default site
}

// Log a request that has been served by an upstream, carrying the upstream response information for statistics
func (router *Router) logUpstreamResponse(r *http.Request, statusCode int, forwardType string, originalHostname string, upstreamHostname string, endpoint *ProxyEndpoint, rrr *dpcore.ResponseRewriteRuleSet) {
	router.logRequestWithResponseInfoAs(r, true, statusCode, forwardType, forwardType, originalHostname, upstreamHostname, endpoint, rrr.UpstreamLatency, rrr.UpstreamContentType)
}

// This logger collect data for the statistical analysis. For log to file logger, check the Logger and LogHTTPRequest handler
func (router *Router) logRequest(r *http.Request, succ bool, statusCode int, forwardType string, originalHostname string, upstreamHostname string, endpoint *ProxyEndpoint) {
	router.logRequestWithResponseInfoAs(r, succ, statusCode, forwardType, forwardType, originalHostname, upstreamHostname, endpoint, 0, "")
}

// logPluginDenial records a request a dynamic capture plugin rejected, the
// same way access rule blocks are recorded. The access log line names the
// plugin and its short reason (plugin-deny:<plugin id>:<reason>); statistics
// count every denial as "plugin-deny", so plugin-chosen values cannot grow
// the statistic maps.
func (router *Router) logPluginDenial(r *http.Request, denial *plugins.Denial, originalHostname string, endpoint *ProxyEndpoint) {
	plugin := denial.Plugin
	if plugin == "" {
		plugin = "unknown"
	}
	logClass := "plugin-deny:" + plugin
	if denial.Reason != "" {
		logClass += ":" + denial.Reason
	}
	router.logRequestWithResponseInfoAs(r, false, denial.Status, logClass, "plugin-deny", originalHostname, "", endpoint, 0, "")
}

func (router *Router) logRequestWithResponseInfoAs(r *http.Request, succ bool, statusCode int, logClass string, statClass string, originalHostname string, upstreamHostname string, endpoint *ProxyEndpoint, upstreamLatency time.Duration, contentType string) {
	// Resolve the client IP once via the trusted-proxy aware resolver so that
	// untrusted proxy headers (X-Forwarded-For, X-Real-IP, etc.) cannot be used
	// to spoof the IP recorded in the log file or the statistics collector.
	clientIP := router.GetClientIPForEndpoint(r, endpoint)

	// Requests that pass here include the ones answered by an upstream
	router.ScanProtector.ObserveResponse(r, originalHostname, clientIP, statusCode)

	// Notes: endpoint can be nil if the request has been handled before a host name can be resolved
	// e.g. Redirection matching rule
	if endpoint == nil || endpoint.shouldLogRequest(succ) {
		// log the http request to file
		router.Option.Logger.LogHTTPRequest(r, logClass, statusCode, originalHostname, upstreamHostname, clientIP)
	}

	if endpoint == nil || router.Option.StatisticCollector == nil {
		// Cannot determine the endpoint for this request, or statistic collector is not set, skip statistic collection
		return
	}

	if endpoint.shouldCollectStatistic(succ) {
		// Collect statistic from request

		go func() {
			countryISOCode := ""
			if router.Option.GeodbStore != nil {
				if countryInfo, err := router.Option.GeodbStore.ResolveCountryCodeFromIP(clientIP); err == nil {
					countryISOCode = countryInfo.CountryIsoCode
				}
			}
			requestInfo := statistic.RequestInfo{
				IpAddr:                        clientIP,
				RequestOriginalCountryISOCode: countryISOCode,
				Succ:                          succ,
				StatusCode:                    statusCode,
				ForwardType:                   statClass,
				RequestMethod:                 r.Method,
				Referer:                       r.Referer(),
				UserAgent:                     r.UserAgent(),
				RequestURL:                    r.Host + r.URL.EscapedPath(),
				Target:                        originalHostname,
				Upstream:                      upstreamHostname,
				Blocked:                       blockedForwardTypes[statClass],
				ProxyRule:                     endpoint.RootOrMatchingDomain,
				UpstreamLatency:               upstreamLatency,
				ContentType:                   contentType,
			}
			router.Option.StatisticCollector.RecordRequest(requestInfo)
		}()
	}
}

// Get the error page manager of the router, nil (serve built-in pages) if not configured
func (router *Router) errorPages() *errorpage.Manager {
	if router == nil || router.Option == nil {
		return nil
	}
	return router.Option.ErrorPageManager
}

// Serve error page with status code, using the template assigned to the action in the error page manager
func serveProxyRequestError(w http.ResponseWriter, statusCode int, router *Router, action errorpage.Action) {
	router.errorPages().ServeErrorPage(w, action, statusCode)
}

// serveStalledRequest answers a client that stopped sending the request body
func serveStalledRequest(w http.ResponseWriter) {
	//The rest of the body cannot be read anymore
	w.Header().Set("Connection", "close")
	http.Error(w, http.StatusText(http.StatusRequestTimeout), http.StatusRequestTimeout)
}
