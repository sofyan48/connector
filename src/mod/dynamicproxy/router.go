package dynamicproxy

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/dpcore"
	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/netutils"
	"github.com/sofyan48/connector/mod/utils"
)

/*
	Dynamic Proxy Router Functions

	This script handle the proxy rules router spawning
	and preparation
*/

// Prepare proxy route generate a proxy handler service object for your endpoint
func (router *Router) PrepareProxyRoute(endpoint *ProxyEndpoint) (*ProxyEndpoint, error) {
	for _, thisOrigin := range endpoint.ActiveOrigins {
		//Create the proxy routing handler
		err := thisOrigin.StartProxy(endpoint.upstreamTLSServerName())
		if err != nil {
			log.Println("Unable to setup upstream " + thisOrigin.OriginIpOrDomain + ": " + err.Error())
			continue
		}
	}

	endpoint.parent = router

	//Prepare proxy routing handler for each of the virtual directories
	for _, vdir := range endpoint.VirtualDirectories {
		vdir.parent = endpoint
		if vdir.BlockAccess {
			//Blocked vdir respond with error page, no proxy needed
			continue
		}

		domain := vdir.Domain
		if len(domain) == 0 {
			//invalid vdir
			continue
		}
		if domain[len(domain)-1:] == "/" {
			domain = domain[:len(domain)-1]
		}

		//Parse the web proxy endpoint
		webProxyEndpoint := domain
		if !strings.HasPrefix("http://", domain) && !strings.HasPrefix("https://", domain) {
			//TLS is not hardcoded in proxy target domain
			if vdir.RequireTLS {
				webProxyEndpoint = "https://" + webProxyEndpoint
			} else {
				webProxyEndpoint = "http://" + webProxyEndpoint
			}
		}

		path, err := url.Parse(webProxyEndpoint)
		if err != nil {
			return nil, err
		}

		proxy := dpcore.NewDynamicProxyCore(path, vdir.MatchingPath, &dpcore.DpcoreOptions{
			IgnoreTLSVerification: vdir.SkipCertValidations,
			FlushInterval:         500 * time.Millisecond,
			UpstreamTLSServerName: endpoint.upstreamTLSServerName(),
		})
		vdir.proxy = proxy
		vdir.parent = endpoint
	}

	// Initialize the exploit detector for this endpoint
	endpoint.InitializeExploitDetector()

	if err := endpoint.ThreatDetection.Validate(); err != nil {
		//Only from a hand-edited config file, the host has to stay available
		router.logThreatDetection("Threat detection is off on "+endpoint.RootOrMatchingDomain, err)
	}

	return endpoint, nil
}

// Add Proxy Route to current runtime. Call to PrepareProxyRoute before adding to runtime
func (router *Router) AddProxyRouteToRuntime(endpoint *ProxyEndpoint) error {
	lookupHostname := strings.ToLower(endpoint.RootOrMatchingDomain)
	if len(endpoint.ActiveOrigins) == 0 {
		//There are no active origins. No need to check for ready
		router.ProxyEndpoints.Store(lookupHostname, endpoint)
		return nil
	}
	if !router.loadBalancer.UpstreamsReady(endpoint.ActiveOrigins) {
		//This endpoint is not prepared
		return errors.New("proxy endpoint not ready. Use PrepareProxyRoute before adding to runtime")
	}
	// Push record into running subdomain endpoints
	router.ProxyEndpoints.Store(lookupHostname, endpoint)
	return nil
}

// Set given Proxy Route as Root. Call to PrepareProxyRoute before adding to runtime
func (router *Router) SetProxyRouteAsRoot(endpoint *ProxyEndpoint) error {
	if !router.loadBalancer.UpstreamsReady(endpoint.ActiveOrigins) {
		//This endpoint is not prepared
		return errors.New("proxy endpoint not ready. Use PrepareProxyRoute before adding to runtime")
	}
	// Push record into running root endpoints
	router.Root = endpoint
	return nil
}

// ProxyEndpoint remove provide global access by key
func (router *Router) RemoveProxyEndpointByRootname(rootnameOrMatchingDomain string) error {
	targetEpt, err := router.LoadProxy(rootnameOrMatchingDomain)
	if err != nil {
		return err
	}

	return targetEpt.Remove()
}

// GetProxyEndpointById retrieves a proxy endpoint by its ID from the Router's ProxyEndpoints map.
// It returns the ProxyEndpoint if found, or an error if not found.
func (h *Router) GetProxyEndpointById(searchingDomain string, includeAlias bool) (*ProxyEndpoint, error) {
	var found *ProxyEndpoint
	h.ProxyEndpoints.Range(func(key, value interface{}) bool {
		proxy, ok := value.(*ProxyEndpoint)
		if ok && (proxy.RootOrMatchingDomain == searchingDomain || (includeAlias && utils.StringInArray(proxy.MatchingDomainAlias, searchingDomain))) {
			found = proxy
			return false // stop iteration
		}
		return true // continue iteration
	})
	if found != nil {
		return found, nil
	}
	return nil, errors.New("proxy rule with given id not found")
}

func (h *Router) GetProxyEndpointByAlias(alias string) (*ProxyEndpoint, error) {
	var found *ProxyEndpoint
	h.ProxyEndpoints.Range(func(key, value interface{}) bool {
		proxy, ok := value.(*ProxyEndpoint)
		if !ok {
			return true
		}
		//Also check for wildcard aliases that matches the alias
		for _, thisAlias := range proxy.MatchingDomainAlias {
			if ok && thisAlias == alias {
				found = proxy
				return false // stop iteration
			} else if ok && strings.HasPrefix(thisAlias, "*") {
				//Check if the alias matches a wildcard alias
				if strings.HasSuffix(alias, thisAlias[1:]) {
					found = proxy
					return false // stop iteration
				}
			}
		}
		return true // continue iteration
	})
	if found != nil {
		return found, nil
	}
	return nil, errors.New("proxy rule with given alias not found")
}

// InitializeExploitDetector initializes or updates the exploit detector for this proxy endpoint
func (pe *ProxyEndpoint) InitializeExploitDetector() {
	if !pe.BlockCommonExploits && !pe.BlockAICrawlers && len(pe.WAFRules) == 0 {
		pe.detector = nil
		return
	}

	exploitRespType := exploits.ExploitsRequestResponseType(pe.MitigationAction)
	detector := exploits.NewExploitDetector(pe.BlockCommonExploits, pe.BlockAICrawlers, exploitRespType)
	if err := detector.SetWAFRules(pe.WAFRules); err != nil && pe.parent != nil && pe.parent.Option.Logger != nil {
		pe.parent.Option.Logger.PrintAndLog("waf", "Skipped invalid WAF rules on "+pe.RootOrMatchingDomain, err)
	}
	pe.detector = detector
}

// handleScanProtection rejects requests from scanners. Return true if the request is blocked
func (router *Router) handleScanProtection(w http.ResponseWriter, r *http.Request, sep *ProxyEndpoint) bool {
	clientIP := router.GetClientIPForEndpoint(r, sep)
	//The default site answers for all names that no host has
	rule := router.ScanProtector.Check(r, clientIP, sep == router.Root)
	timedOut := false
	if rule == "" {
		//Only clients that are not banned have their body read
		var body []byte
		if body, timedOut = router.ScanProtector.ReadBody(r, http.NewResponseController(w).SetReadDeadline); timedOut {
			rule = scanprotect.RuleBodyTimeout
		} else {
			rule = router.ScanProtector.CheckBody(r, clientIP, body)
		}
	}
	if rule == "" {
		return false
	}
	router.recordSecurityEvent(r, r.Host, clientIP, secevents.Event{
		Type:     secevents.TypeScan,
		Severity: secevents.SeverityLow,
		Action:   secevents.ActionBlocked,
		Rule:     rule,
	})
	status := http.StatusForbidden
	if timedOut {
		//The rest of the body cannot be read anymore
		status = http.StatusRequestTimeout
		w.Header().Set("Connection", "close")
	}
	http.Error(w, http.StatusText(status), status)
	router.logRequest(r, false, status, "scan-blocked", strings.Split(r.Host, ":")[0], "blocked", sep)
	return true
}

// handleExploitDetection checks the request against the custom WAF rules and the
// built-in exploit patterns of the endpoint. blocked is true if the request was rejected.
// clean is what the WAF rules did not find, for beginThreatInspection
func (router *Router) handleExploitDetection(w http.ResponseWriter, r *http.Request, sep *ProxyEndpoint, originalHostname string) (blocked bool, clean exploits.CleanSets) {
	detector := sep.detector
	if detector == nil {
		return false, clean
	}

	if detector.HasWAFRules() {
		if blocked, clean = router.handleWAFRules(w, r, sep, originalHostname); blocked {
			return true, clean
		}
	}

	if detector.CheckIsAttack(w, r) {
		if detector.CheckCommonExploits && detector.RequestContainCommonExploits(r) {
			//The names of the parameters only, a search field can send a request for each letter
			names := slices.Sorted(maps.Keys(r.URL.Query()))
			router.ScanProtector.ObserveAttack(r, originalHostname, router.GetClientIPForEndpoint(r, sep),
				"common exploit "+r.URL.Path+"?"+strings.Join(names, "&"))
		}
		router.recordSecurityEvent(r, originalHostname, router.GetClientIPForEndpoint(r, sep), secevents.Event{
			Type:     secevents.TypeExploit,
			Severity: secevents.SeverityMedium,
			Action:   secevents.ActionBlocked,
			Rule:     "Built-in exploit and crawler checks",
		})
		router.logRequest(r, false, detector.GetResponseStatusCode(), "exploit-blocked", originalHostname, "blocked", sep)
		return true, clean
	}
	return false, clean
}

// handleWAFRules evaluates the custom WAF rules. denied is true if the request was rejected.
// An allow rule only ends the evaluation of the custom rules, later checks still apply
func (router *Router) handleWAFRules(w http.ResponseWriter, r *http.Request, sep *ProxyEndpoint, originalHostname string) (denied bool, clean exploits.CleanSets) {
	clientIP := router.GetClientIPForEndpoint(r, sep)
	wafRequest := &exploits.WAFRequest{
		Request:  r,
		OriginIP: netutils.GetRequesterIPUntrusted(r),
		UserIP:   clientIP,
		RegionCode: func() string {
			return router.resolveCountryCode(clientIP)
		},
		SetReadDeadline: http.NewResponseController(w).SetReadDeadline,
	}
	rule, previewed := sep.detector.EvaluateWAFRules(wafRequest)

	logMatch := func(outcome string, match *exploits.WAFMatch) {
		if router.Option.Logger == nil {
			return
		}
		message := fmt.Sprintf("%s rule %d %s matched on %s: %s %q from %s",
			outcome, match.Priority, match.Action, sep.RootOrMatchingDomain, r.Method, r.URL.EscapedPath(), clientIP)
		if len(match.Signatures) > 0 {
			message += ", signatures: " + strings.Join(match.Signatures, " ")
		}
		router.Option.Logger.PrintAndLog("waf", message, nil)
	}
	recordMatch := func(action secevents.Action, match *exploits.WAFMatch) {
		event := secevents.Event{
			Type:     secevents.TypeWAF,
			Severity: secevents.SeverityMedium,
			Action:   action,
			Rule:     fmt.Sprintf("Rule %d", match.Priority),
			Detail:   match.Description,
		}
		if len(match.Signatures) > 0 {
			//An attack signature is a stronger sign than a rule on e.g. the path
			event.Severity = secevents.SeverityHigh
			event.Detail = strings.Join(match.Signatures, " ")
		}
		router.recordSecurityEvent(r, originalHostname, clientIP, event)
	}
	if previewed != nil {
		logMatch("Preview", previewed)
		recordMatch(secevents.ActionPreview, previewed)
	}
	if wafRequest.BodyTimedOut {
		router.recordSecurityEvent(r, originalHostname, clientIP, secevents.Event{
			Type:     secevents.TypeWAF,
			Severity: secevents.SeverityLow,
			Action:   secevents.ActionBlocked,
			Rule:     "Body timeout",
			Detail:   "The request body did not arrive in time to be inspected",
		})
		//The rest of the body cannot be read anymore, so the request cannot be forwarded
		w.Header().Set("Connection", "close")
		http.Error(w, http.StatusText(http.StatusRequestTimeout), http.StatusRequestTimeout)
		router.logRequestWithResponseInfoAs(r, false, http.StatusRequestTimeout, "exploit-blocked:waf-body-timeout", "waf-blocked", originalHostname, "blocked", sep, 0, "")
		return true, clean
	}
	if rule == nil || rule.Action == exploits.WAFActionAllow {
		return false, wafRequest.CleanSets()
	}

	if len(rule.Signatures) > 0 {
		//The access log has no room for the signatures, which are needed to tune false positives
		logMatch("Enforced", rule)
		router.ScanProtector.ObserveAttack(r, originalHostname, clientIP, "waf "+r.URL.Path+" "+strings.Join(rule.Signatures, " "))
	}
	recordMatch(secevents.ActionBlocked, rule)
	statusCode := rule.DenyStatusCode()
	http.Error(w, http.StatusText(statusCode), statusCode)
	//Name the rule in the access log only, statistics count every block of a WAF rule as "waf-blocked"
	logClass := fmt.Sprintf("exploit-blocked:waf-%d", rule.Priority)
	router.logRequestWithResponseInfoAs(r, false, statusCode, logClass, "waf-blocked", originalHostname, "blocked", sep, 0, "")
	return true, clean
}
