package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sofyan48/connector/mod/dynamicproxy/dpcore"
	"github.com/sofyan48/connector/mod/plugins/connector_plugin"
)

// sniffClient asks plugins about requests. Every proxied request waits for the answer
var sniffClient = &http.Client{Timeout: 30 * time.Second}

// StartDynamicForwardRouter create and start a dynamic forward router for
// this plugin
func (p *Plugin) StartDynamicForwardRouter() error {
	// Create a new dpcore object to forward the traffic to the plugin
	targetURL, err := url.Parse("http://127.0.0.1:" + strconv.Itoa(p.AssignedPort) + p.Spec.DynamicCaptureIngress)
	if err != nil {
		fmt.Println("Failed to parse target URL: "+targetURL.String(), err)
		return err
	}
	thisRouter := dpcore.NewDynamicProxyCore(targetURL, "", &dpcore.DpcoreOptions{})
	p.dynamicRouteProxy = thisRouter
	return nil
}

// StopDynamicForwardRouter stops the dynamic forward router for this plugin
func (p *Plugin) StopDynamicForwardRouter() {
	if p.dynamicRouteProxy != nil {
		p.dynamicRouteProxy = nil
	}
}

// AcceptDynamicRoute returns whether this plugin accepts dynamic route
func (p *Plugin) AcceptDynamicRoute() bool {
	return p.Spec.DynamicCaptureSniff != "" && p.Spec.DynamicCaptureIngress != ""
}

// Denial is a request a dynamic capture sniffer rejected (286). Connector has
// already answered the client; the router only records it in the log.
type Denial struct {
	Status int
	Plugin string // ID of the plugin that denied the request, as a short token
	Reason string // short token from X-Connector-Deny-Reason, may be empty
}

// maxDenyReasonLen caps the plugin-chosen reason that ends up in the access log.
const maxDenyReasonLen = 64

// sanitizeDenyReason turns the plugin's reason into a short single-line token:
// letters, digits, '.', '_' and '-' are kept, every other run becomes one '-'.
func sanitizeDenyReason(reason string) string {
	var b strings.Builder
	dash := false
	for _, c := range reason {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
		if ok {
			b.WriteRune(c)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= maxDenyReasonLen {
			break
		}
	}
	out := b.String()
	if len(out) > maxDenyReasonLen {
		out = out[:maxDenyReasonLen]
	}
	return strings.TrimRight(out, "-")
}

// HandleDynamicRoute asks the plugin's sniff endpoint about the request.
// handled is true when the plugin took the request or denied it; denial is
// set only for a deny, so the caller can log it.
func (p *Plugin) HandleDynamicRoute(w http.ResponseWriter, r *http.Request, clientIP string) (handled bool, denial *Denial) {
	//Make sure p.Spec.DynamicCaptureSniff and p.Spec.DynamicCaptureIngress are not empty and start with /
	if !p.AcceptDynamicRoute() {
		return false, nil
	}

	//Make sure the paths start with / and do not end with /
	if !strings.HasPrefix(p.Spec.DynamicCaptureSniff, "/") {
		p.Spec.DynamicCaptureSniff = "/" + p.Spec.DynamicCaptureSniff
	}
	p.Spec.DynamicCaptureSniff = strings.TrimSuffix(p.Spec.DynamicCaptureSniff, "/")
	if !strings.HasPrefix(p.Spec.DynamicCaptureIngress, "/") {
		p.Spec.DynamicCaptureIngress = "/" + p.Spec.DynamicCaptureIngress
	}
	p.Spec.DynamicCaptureIngress = strings.TrimSuffix(p.Spec.DynamicCaptureIngress, "/")

	//Send the request to the sniff endpoint
	sniffURL, err := url.Parse("http://127.0.0.1:" + strconv.Itoa(p.AssignedPort) + p.Spec.DynamicCaptureSniff + "/")
	if err != nil {
		//Error when parsing the sniff URL, let the next plugin handle the request
		return false, nil
	}

	// Create an instance of CustomRequest with the original request's data
	forwardReq := connector_plugin.EncodeForwardRequestPayload(r, clientIP)

	// Encode the custom request object into JSON
	jsonData, err := json.Marshal(forwardReq)
	if err != nil {
		// Error when encoding the request, let the next plugin handle the request
		return false, nil
	}

	//Generate a unique request ID
	uniqueRequestID := uuid.New().String()

	req, err := http.NewRequestWithContext(r.Context(), "POST", sniffURL.String(), bytes.NewBuffer(jsonData))
	if err != nil {
		// Error when creating the request, let the next plugin handle the request
		return false, nil
	}
	req.Header.Set("Content-Type", "application/json")
	setPluginHeader(req.Header, "RequestID", uniqueRequestID)

	resp, err := sniffClient.Do(req)
	if r.Context().Err() != nil {
		// The client is gone, there is nobody left to answer
		if err == nil {
			resp.Body.Close()
		}
		return true, nil
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		// The plugin may be there to block requests, so do not let this one pass unchecked
		http.Error(w, http.StatusText(http.StatusGatewayTimeout), http.StatusGatewayTimeout)
		return true, &Denial{Status: http.StatusGatewayTimeout, Plugin: sanitizeDenyReason(p.Spec.ID), Reason: "sniff-timeout"}
	}
	if err != nil {
		// Error when sending the request, let the next plugin handle the request
		return false, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode == int(connector_plugin.ControlStatusCode_DENY) {
		// Plugin asked Connector to reject this request. Answer the client directly
		// and do not forward the request anywhere.
		status := http.StatusForbidden
		if v, err := strconv.Atoi(getPluginHeader(resp.Header, "Deny-Status")); err == nil && v >= 400 && v <= 599 {
			status = v
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(status)
		w.Write([]byte(http.StatusText(status)))
		return true, &Denial{Status: status, Plugin: sanitizeDenyReason(p.Spec.ID), Reason: sanitizeDenyReason(getPluginHeader(resp.Header, "Deny-Reason"))}
	}

	if resp.StatusCode != http.StatusOK {
		// Sniff endpoint did not return OK, let the next plugin handle the request
		return false, nil
	}

	p.dynamicRouteProxy.ServeHTTP(w, r, &dpcore.ResponseRewriteRuleSet{
		UseTLS:          false,
		OriginalHost:    r.Host,
		ProxyDomain:     "127.0.0.1:" + strconv.Itoa(p.AssignedPort),
		NoCache:         true,
		PathPrefix:      p.Spec.DynamicCaptureIngress,
		AllowUpgrade:    true,
		UpstreamHeaders: pluginHeader("RequestID", uniqueRequestID),
	})
	return true, nil
}
