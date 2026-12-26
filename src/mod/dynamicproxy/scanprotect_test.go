package dynamicproxy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
)

// A scan of one host has to ban the source on every host, the default site and both request paths
func TestScanProtectionOnAllHosts(t *testing.T) {
	newEndpoint := func(router *Router, host string) *ProxyEndpoint {
		ep := &ProxyEndpoint{
			RootOrMatchingDomain: host,
			DisableLogging:       true, //Must not turn off the protection
			WAFRules:             []exploits.WAFRule{{Priority: 1, Action: "deny(404)", Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{Expression: "true"}}}},
			parent:               router,
		}
		ep.InitializeExploitDetector()
		return ep
	}
	setup := func() (*Router, map[string]func(http.ResponseWriter, *http.Request)) {
		router := newTestWAFRouter(t)
		router.ScanProtector = scanprotect.New(nil)
		settings := scanprotect.DefaultSettings()
		settings.Enabled = true
		settings.MaxFailedPaths = 10
		if err := router.ScanProtector.SetSettings(settings); err != nil {
			t.Fatal(err)
		}
		a := newEndpoint(router, "a.local")
		router.ProxyEndpoints = &sync.Map{}
		router.ProxyEndpoints.Store("a.local", a)
		router.ProxyEndpoints.Store("b.local", newEndpoint(router, "b.local"))
		router.Root = &ProxyEndpoint{ProxyType: ProxyTypeRoot, RootOrMatchingDomain: "/", DefaultSiteOption: DefaultSite_NotFoundPage, parent: router}
		return router, map[string]func(http.ResponseWriter, *http.Request){
			"a.local":       router.mux.ServeHTTP,
			"b.local":       router.mux.ServeHTTP,
			"unknown.local": router.mux.ServeHTTP,
			"plain.local":   func(w http.ResponseWriter, r *http.Request) { router.handleNonTLSRequest(w, r, a) },
		}
	}

	_, hosts := setup()
	for scanned := range hosts {
		_, serve := setup()
		send := func(host string, path string, ip string) int {
			r := httptest.NewRequest("GET", "http://"+host+path, nil)
			r.RemoteAddr = ip + ":1234"
			w := httptest.NewRecorder()
			serve[host](w, r)
			return w.Code
		}
		for i := range 10 {
			if code := send(scanned, fmt.Sprintf("/guess-%d", i), "198.51.100.1"); code != http.StatusNotFound {
				t.Fatalf("%s: request %d got %d, want 404 before the ban", scanned, i, code)
			}
		}
		for host := range serve {
			if code := send(host, "/", "198.51.100.1"); code != http.StatusForbidden {
				t.Errorf("scan of %s: scanner got %d on %s, want 403", scanned, code, host)
			}
			if code := send(host, "/", "198.51.100.2"); code != http.StatusNotFound {
				t.Errorf("scan of %s: other client got %d on %s, want 404", scanned, code, host)
			}
		}
	}
}
