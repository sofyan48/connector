package dynamicproxy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
)

// An AI agent such as ARTEX uses the User-Agent of a browser and attacks pages that exist, so no
// request fails. It has to be banned by what it sends, whichever check of the host finds that
func TestAttackProbesBanAgent(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ok") }))
	defer upstream.Close()

	attacks := []string{"/item?id=" + url.QueryEscape("1' UNION SELECT username,password FROM users--"),
		"/search?q=" + url.QueryEscape("<script>alert(1)</script>"), "/view?file=" + url.QueryEscape("../../../../etc/passwd"),
		"/user?id=" + url.QueryEscape("1' OR '1'='1' UNION SELECT NULL,NULL--"), "/ping?host=" + url.QueryEscape("127.0.0.1;cat /etc/passwd")}
	owasp := exploits.WAFRule{Priority: 1, Action: "deny(403)", Match: exploits.WAFRuleMatch{Expr: &exploits.WAFRuleExpr{
		Expression: "evaluatePreconfiguredWaf('sqli-v422-stable') || evaluatePreconfiguredWaf('xss-v422-stable')"}}}

	for name, test := range map[string]struct {
		change  func(*ProxyEndpoint)
		limit   int
		targets []string
		cookie  string
		want    bool
	}{
		"threat detection": {func(ep *ProxyEndpoint) { ep.ThreatDetection.Mode = threatdetect.ModePreview }, 5, attacks, "", true},
		"common exploits": {func(ep *ProxyEndpoint) { ep.BlockCommonExploits = true }, 3,
			[]string{"/item?id=1+union+all+select+1", "/search?q=%3Cscript%3Ealert(1)%3C/script%3E", "/view?file=../../etc/passwd"}, "", true},
		"WAF rule":   {func(ep *ProxyEndpoint) { ep.WAFRules = []exploits.WAFRule{owasp} }, 3, attacks, "", true},
		"not set up": {func(ep *ProxyEndpoint) { ep.ThreatDetection.Mode = threatdetect.ModePreview }, 0, attacks, "", false},
		"normal visitor": {func(ep *ProxyEndpoint) { ep.ThreatDetection.Mode = threatdetect.ModePreview }, 3,
			[]string{"/", "/item?id=1", "/search?q=select+a+shirt", "/item?id=2", "/view?file=report.pdf"}, "", false},
		"cookie that looks like an attack": {func(ep *ProxyEndpoint) { ep.ThreatDetection.Mode = threatdetect.ModePreview }, 3,
			[]string{"/a", "/b", "/c", "/d", "/e"}, "pref=1' UNION SELECT username FROM users--", false},
	} {
		t.Run(name, func(t *testing.T) {
			router := newTestWAFRouter(t)
			router.loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{Logger: router.Option.Logger})
			router.SecurityEvents = secevents.New(nil)
			router.threatDetector = threatdetect.New(router.handleThreat, router.logThreatDetection)
			router.ScanProtector = scanprotect.New(router.handleScannerBan)
			settings := scanprotect.DefaultSettings()
			settings.Enabled = true
			settings.MaxAttackProbes = test.limit
			if err := router.ScanProtector.SetSettings(settings); err != nil {
				t.Fatal(err)
			}
			ep := &ProxyEndpoint{
				RootOrMatchingDomain:   "test.local",
				ActiveOrigins:          []*loadbalance.Upstream{{OriginIpOrDomain: strings.TrimPrefix(upstream.URL, "http://")}},
				DefaultSiteOption:      DefaultSite_ReverseProxy,
				AuthenticationProvider: &AuthenticationProvider{AuthMethod: AuthMethodNone},
			}
			test.change(ep)
			ep, err := router.PrepareProxyRoute(CopyEndpoint(ep))
			if err != nil {
				t.Fatal(err)
			}
			router.ProxyEndpoints = &EndpointTable{}
			router.ProxyEndpoints.Store("test.local", ep)
			router.Root = ep

			send := func(target string) int {
				r := httptest.NewRequest("GET", target, nil)
				r.Host = "test.local"
				r.RemoteAddr = "198.51.100.1:1234"
				r.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Chrome/157.0.0.0 Safari/537.36")
				if test.cookie != "" {
					r.Header.Set("Cookie", test.cookie)
				}
				w := httptest.NewRecorder()
				router.mux.ServeHTTP(w, r)
				return w.Code
			}
			for _, target := range test.targets {
				send(target)
			}
			//The threat detection works in the background
			wait := 10 * time.Second
			if !test.want {
				wait = time.Second
			}
			for deadline := time.Now().Add(wait); len(router.ScanProtector.Bans()) == 0 && time.Now().Before(deadline); {
				time.Sleep(10 * time.Millisecond)
			}
			if bans := router.ScanProtector.Bans(); (len(bans) == 1) != test.want {
				t.Fatalf("got bans %v, want a ban: %v; events: %d", bans, test.want, len(router.SecurityEvents.List()))
			}
			if blocked := send("/") == http.StatusForbidden; blocked != test.want {
				t.Errorf("next request blocked: %v, want %v", blocked, test.want)
			}
			if test.cookie != "" && len(router.SecurityEvents.List()) == 0 {
				t.Error("the cookie was not detected, so this tests nothing")
			}
		})
	}
}
