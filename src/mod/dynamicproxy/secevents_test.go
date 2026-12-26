package dynamicproxy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
)

// Every kind of detection has to be recorded, on both the main and the plain HTTP request path
func TestSecurityEvents(t *testing.T) {
	expr := func(priority int, preview bool, expression string) exploits.WAFRule {
		return exploits.WAFRule{Priority: priority, Description: "test", Action: "deny(403)", Preview: preview,
			Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{Expression: expression}}}
	}
	for _, plainHTTP := range []bool{false, true} {
		router := newTestWAFRouter(t)
		router.ScanProtector = scanprotect.New(router.handleScannerBan)
		reported := []string{}
		router.Option.OnScannerBan = func(detection scanprotect.Detection) {
			reported = append(reported, detection.Source+" "+detection.Host)
		}
		router.SecurityEvents = secevents.New(nil)
		settings := scanprotect.DefaultSettings()
		settings.Enabled = true
		if err := router.ScanProtector.SetSettings(settings); err != nil {
			t.Fatal(err)
		}
		ep := &ProxyEndpoint{
			RootOrMatchingDomain: "test.local",
			DisableLogging:       true,
			BlockCommonExploits:  true,
			WAFRules: []exploits.WAFRule{
				expr(1, true, "request.path == '/preview'"),
				expr(2, false, "request.path == '/preview' || request.path == '/deny'"),
				expr(3, false, "evaluatePreconfiguredWaf('sqli-v422-stable', {'sensitivity': 1})"),
			},
			RequireRateLimit: true,
			parent:           router,
		}
		ep.InitializeExploitDetector()
		router.ProxyEndpoints = &sync.Map{}
		router.ProxyEndpoints.Store("test.local", ep)

		send := func(ip string, target string, userAgent string, rateLimit int64) {
			ep.RateLimit = rateLimit
			r := httptest.NewRequest("GET", "http://test.local:8080"+target, nil)
			r.RemoteAddr = ip + ":1234"
			r.Header.Set("User-Agent", userAgent)
			if plainHTTP {
				router.handleNonTLSRequest(httptest.NewRecorder(), r, ep)
			} else {
				router.mux.ServeHTTP(httptest.NewRecorder(), r)
			}
		}
		send("198.51.100.1", "/preview?token=secret", "test", 1000)
		send("198.51.100.1", "/deny", "test", 1000)
		send("198.51.100.1", "/?id=1%27%20OR%20%271%27=%271", "test", 1000)
		send("198.51.100.1", "/?a=<script>", "test", 1000)
		send("198.51.100.1", "/", "test", 1)
		send("198.51.100.2", "/", "norma/0.4", 1000)
		send("198.51.100.2", "/", "test", 1000)

		if strings.Join(reported, ",") != "198.51.100.2 test.local:8080" {
			t.Errorf("reported bans: %v", reported)
		}
		got := []string{}
		for _, e := range router.SecurityEvents.List() {
			got = append(got, fmt.Sprintf("%s %s %s %s x%d", e.Type, e.Action, e.Severity, e.Rule, e.Count))
			if e.Host != "test.local" || e.Method != http.MethodGet || strings.Contains(fmt.Sprintf("%+v", e), "secret") {
				t.Errorf("unexpected details: %+v", e)
			}
		}
		want := []string{
			"waf preview medium Rule 1 x1",
			"waf blocked medium Rule 2 x2",
			"waf blocked high Rule 3 x1",
			"exploit blocked medium Built-in exploit and crawler checks x1",
			"ratelimit blocked low Rate limit x1",
			"scan banned high Scanner User-Agent x1",
			"scan blocked low Banned client or scanner x2",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("plain HTTP %v: got\n%s\nwant\n%s", plainHTTP, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
