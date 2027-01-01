package dynamicproxy

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"testing/iotest"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/redirection"
	"github.com/sofyan48/connector/mod/info/logger"
)

func newTestWAFRouter(t *testing.T) *Router {
	t.Helper()
	l, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	router := newTestRateLimitRouter(t, false)
	router.Option.Logger = l
	router.Option.RedirectRuleTable = &redirection.RuleTable{}
	router.mux = &ProxyHandler{Parent: router}
	return router
}

// Custom WAF rules must be enforced on both the main and the plain HTTP request path.
func TestWAFRulesOnBothRequestPaths(t *testing.T) {
	router := newTestWAFRouter(t)
	ep := &ProxyEndpoint{
		RootOrMatchingDomain: "test.local",
		BlockCommonExploits:  true,
		MitigationAction:     int(exploits.ExploitRequestResponseTypeNotFound),
		WAFRules: []exploits.WAFRule{
			{Priority: 10, Action: "allow", Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{Expression: "request.path == '/admin/login'"}}},
			{Priority: 20, Action: "deny(403)", Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{Expression: "request.path.startsWith('/admin')"}}},
		},
		parent: router,
	}

	// The rules and the detector have to survive a config update
	ep = CopyEndpoint(ep)
	ep.parent = router
	if len(ep.WAFRules) != 2 || ep.detector == nil {
		t.Fatal("WAF rules lost when copying the endpoint")
	}

	w := httptest.NewRecorder()
	if blocked, _ := router.handleExploitDetection(w, httptest.NewRequest("GET", "/admin", nil), ep, "test.local"); !blocked || w.Code != http.StatusForbidden {
		t.Errorf("main path: matching request not blocked, status %d", w.Code)
	}
	if blocked, _ := router.handleExploitDetection(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), ep, "test.local"); blocked {
		t.Error("main path: clean request blocked")
	}
	if blocked, _ := router.handleExploitDetection(httptest.NewRecorder(), httptest.NewRequest("GET", "/admin/login", nil), ep, "test.local"); blocked {
		t.Error("main path: allow rule not applied")
	}
	// An allow rule must not turn off the built-in checks
	w = httptest.NewRecorder()
	if blocked, _ := router.handleExploitDetection(w, httptest.NewRequest("GET", "/admin/login?a=<script>", nil), ep, "test.local"); !blocked || w.Code != http.StatusNotFound {
		t.Errorf("main path: built-in checks skipped after an allow rule, status %d", w.Code)
	}

	w = httptest.NewRecorder()
	router.handleNonTLSRequest(w, httptest.NewRequest("GET", "/admin", nil), ep)
	if w.Code != http.StatusForbidden {
		t.Errorf("plain HTTP path: got status %d, want 403", w.Code)
	}
}

// The rate limit has to protect the WAF rules, which can be expensive
func TestRateLimitBeforeWAFRules(t *testing.T) {
	router := newTestWAFRouter(t)
	ep := &ProxyEndpoint{
		RootOrMatchingDomain: "test.local",
		RequireRateLimit:     true,
		RateLimit:            2, //Rejects from the second request on
		WAFRules:             []exploits.WAFRule{{Priority: 1, Action: "deny(403)", Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{Expression: "true"}}}},
		parent:               router,
	}
	ep.InitializeExploitDetector()
	router.ProxyEndpoints = &EndpointTable{}
	router.ProxyEndpoints.Store("test.local", ep)

	for name, serve := range map[string]func(http.ResponseWriter, *http.Request){
		"main path":       router.mux.ServeHTTP,
		"plain HTTP path": func(w http.ResponseWriter, r *http.Request) { router.handleNonTLSRequest(w, r, ep) },
	} {
		router.rateLimitCounter.Clear()
		codes := []int{}
		for range 3 {
			w := httptest.NewRecorder()
			serve(w, httptest.NewRequest("GET", "http://test.local/", nil))
			codes = append(codes, w.Code)
		}
		if codes[0] != http.StatusForbidden || codes[2] != http.StatusTooManyRequests {
			t.Errorf("%s: got %v, want 403 first and 429 over the limit", name, codes)
		}
	}
}

// A request that cannot be inspected in time is not forwarded, whatever the rules say
func TestWAFBodyTimeout(t *testing.T) {
	router := newTestWAFRouter(t)
	ep := &ProxyEndpoint{
		RootOrMatchingDomain: "test.local",
		WAFRules:             []exploits.WAFRule{{Priority: 1, Action: "deny(403)", Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{Expression: "evaluatePreconfiguredWaf('xss-v422-stable')"}}}},
		parent:               router,
	}
	ep.InitializeExploitDetector()
	r := httptest.NewRequest("POST", "http://test.local/", iotest.ErrReader(os.ErrDeadlineExceeded))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	if blocked, _ := router.handleExploitDetection(w, r, ep, "test.local"); !blocked || w.Code != http.StatusRequestTimeout {
		t.Errorf("got status %d, want 408", w.Code)
	}
}
