package scanprotect

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const browser = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/157.0.0.0 Safari/537.36"

func newTestProtector(t *testing.T, change func(*Settings)) (*Protector, *time.Time, *[]string) {
	t.Helper()
	logs := &[]string{}
	var logMutex sync.Mutex
	now := time.Unix(1000, 0)
	p := New(func(detection Detection) {
		logMutex.Lock()
		defer logMutex.Unlock()
		*logs = append(*logs, detection.Message)
	})
	p.now = func() time.Time { return now }
	settings := DefaultSettings()
	settings.Enabled = true
	settings.MaxFailedPaths = 10
	settings.WindowSeconds = 60
	if change != nil {
		change(&settings)
	}
	if err := p.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	return p, &now, logs
}

func request(path string, userAgent string) *http.Request {
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("User-Agent", userAgent)
	return r
}

func scan(p *Protector, ip string, count int, status int) {
	for i := 0; i < count; i++ {
		p.ObserveResponse(request(fmt.Sprintf("/guess-%d", i), browser), "test.local", ip, status)
	}
}

func TestScannerUserAgents(t *testing.T) {
	for userAgent, want := range map[string]bool{
		"norma/0.4":                true,
		"artex-enrich/1.0":         true,
		"ARTEX-Assessment/1.0":     true,
		"ArtexFleet-Recon/1.0":     true,
		"ArtexProbe":               true,
		"Mozilla/5.0 ARTeX":        true,
		"scopeweaver":              true,
		"Mozilla/5.0 HexStrike-AI": true,
		"Mozilla/5.0 (X11; Linux x86_64) artex-i28722":                                    true,
		"Mozilla/5.0 (compatible; artx-security)":                                         true,
		"Mozilla/5.0 zgrab/0.x":                                                           true,
		"ivre-masscan/1.3 https://github.com/robertdavidgraham/":                          true,
		"zmap-proxy-probe/1.0":                                                            true,
		"Mozilla/5.0 (compatible; Nmap Scripting Engine; https://nmap.org/book/nse.html)": true,
		"Mozilla/5.0 (l9scan/2.0.1; +https://leakix.net)":                                 true,
		"l9explore/1.2.2":                                                                 true,
		"Mozilla/5.0 (compatible; CensysInspect/1.1; +https://about.censys.io/)":          true,
		"Mozilla/5.0 (compatible; Infrawatch/1.0; +https://infrawat.ch/)":                 true,
		"Mozilla/5.0 (X11; Linux x86_64) Chrome/140.0.0.0 Safari/537.36 ModatScanner/1.0": true,
		"Mozilla/5.0 (compatible; Odin; https://docs.getodin.com/)":                       true,
		"Hello from Palo Alto Networks, find out more about our scans":                    true,
		"libredtail-http":         true,
		"rcekit/1.0":              true,
		"Hello, world":            true,
		browser:                   false,
		"curl/8.7.1":              false,
		"python-requests/2.34.2":  false,
		"Go-http-client/1.1":      false,
		"Mozilla/5.0":             false,
		"Sunmap/2.0":              false,
		"Hello, world wide web":   false,
		"Mozilla/5.0 (Odin; x64)": false,
		"":                        false,
		"BRTEX/2.0":               false,
		"stryx-verify/1.0":        false,
		"SmartExplorer/1.0":       false,
		"Paranorma/1.0":           false,
		"Mozilla/5.0 Vartex":      false,
	} {
		p, _, _ := newTestProtector(t, nil)
		if got := p.ShouldBlock(request("/", userAgent), "198.51.100.1"); got != want {
			t.Errorf("%q: got %v, want %v", userAgent, got, want)
		}
		//The rest of the traffic of such a source uses other User-Agents
		if got := p.ShouldBlock(request("/", browser), "198.51.100.1"); got != want {
			t.Errorf("request after %q: got %v, want %v", userAgent, got, want)
		}
	}
}

func TestExploitPaths(t *testing.T) {
	for path, want := range map[string]bool{
		"/vendor/phpunit/phpunit/src/Util/PHP/eval-stdin.php":   true,
		"/phpunit/phpunit/Util/PHP/eval-stdin.php?c=id":         true,
		"/_ignition/execute-solution":                           true,
		"/boaform/admin/formLogout//boaform/admin/formTracert6": true,
		"/boafrm/formSysCmd?cmd=id":                             true,
		"/goform/formSysCmd":                                    true,
		"/GponForm/diag_Form?images/":                           true,
		"/SDK/webLanguage":                                      true,
		"/cgi-bin/luci/;stok=/locale":                           true,
		"/$(pwd)/%2eenv":                                        true,
		"/":                                                     false,
		"/.env":                                                 false,
		"/boaform/admin/formLogin":                              false,
		"/goform/formPingStatus":                                false,
		"/cgi-bin/luci/":                                        false,
		"/docs/eval-stdin.php.html":                             false,
		"/sdk/weblanguage/en":                                   false,
		"/blog/_ignition/execute-solution":                      false,
	} {
		p, _, logs := newTestProtector(t, nil)
		if got := p.ShouldBlock(request(path, browser), "198.51.100.1"); got != want {
			t.Errorf("%s: got %v, want %v", path, got, want)
		}
		//One request is enough, whatever the upstream would have answered
		if got := p.ShouldBlock(request("/", browser), "198.51.100.1"); got != want {
			t.Errorf("request after %s: got %v, want %v", path, got, want)
		}
		if want && (len(*logs) != 1 || !strings.Contains((*logs)[0], "exploit attempt")) {
			t.Errorf("%s: want one exploit message, got %v", path, *logs)
		}
	}

	//A private address is often shared: the request is rejected, the address is not banned
	p, _, _ := newTestProtector(t, nil)
	if !p.ShouldBlock(request("/SDK/webLanguage", browser), "10.0.0.5") || p.ShouldBlock(request("/", browser), "10.0.0.5") || len(p.Bans()) != 0 {
		t.Error("private address: the exploit must be rejected without a ban")
	}

	p, _, _ = newTestProtector(t, func(s *Settings) { s.Preview = true })
	if p.ShouldBlock(request("/SDK/webLanguage", browser), "198.51.100.1") || len(p.Bans()) != 1 {
		t.Error("preview: the exploit must be listed, not rejected")
	}
}

func TestFailedPaths(t *testing.T) {
	p, now, logs := newTestProtector(t, nil)
	const ip = "198.51.100.1"
	blocked := func(ip string) bool { return p.ShouldBlock(request("/", browser), ip) }

	scan(p, ip, 9, 404)
	for i := 0; i < 50; i++ {
		p.ObserveResponse(request(fmt.Sprintf("/guess-0?try=%d", i), browser), "test.local", ip, 404)
	}
	for _, status := range []int{200, 302, 408, 429, 499, 500, 502} {
		scan(p, "198.51.100.2", 50, status)
	}
	if blocked(ip) || blocked("198.51.100.2") {
		t.Fatal("banned below the limit")
	}

	//The window ends before the limit is reached
	*now = now.Add(61 * time.Second)
	p.ObserveResponse(request("/one-more", browser), "test.local", ip, 404)
	if blocked(ip) {
		t.Fatal("paths of an earlier window were counted")
	}

	scan(p, ip, 10, 403)
	if !blocked(ip) || blocked("198.51.100.2") {
		t.Fatal("only the scanner must be banned")
	}
	if len(*logs) != 1 || len(p.Bans()) != 1 || !strings.HasSuffix((*logs)[0], "last on test.local") {
		t.Fatalf("want one ban and one message, got %v %v", p.Bans(), *logs)
	}

	*now = now.Add(61 * time.Minute)
	if blocked(ip) || len(p.Bans()) != 0 {
		t.Fatal("ban did not expire")
	}
	scan(p, ip, 10, 404)
	if !blocked(ip) || !p.Unban(ip) || blocked(ip) || p.Unban(ip) {
		t.Fatal("ban again and unban failed")
	}
}

func TestSources(t *testing.T) {
	p, _, _ := newTestProtector(t, func(s *Settings) { s.ExemptIPs = []string{"203.0.113.0/24", " 2001:db8:1::5 ", ""} })
	for _, c := range []struct {
		scanner, client string
		want            bool
	}{
		{"203.0.113.9", "203.0.113.9", false},
		{"::ffff:203.0.113.9", "203.0.113.9", false},
		{"::ffff:198.51.100.7", "198.51.100.7", true},
		{"2001:db8:2::1", "2001:db8:2::ffff", true}, //Same /64
		{"2001:db8:3::1", "2001:db8:3:1::1", false},
		{"2001:db8:1::5", "2001:db8:1::5", false},
		{"172.17.0.1", "172.17.0.1", false}, //Often shared by all clients
		{"127.0.0.1", "127.0.0.1", false},
		{"", "", false},
	} {
		scan(p, c.scanner, 20, 404)
		if got := p.ShouldBlock(request("/", browser), c.client); got != c.want {
			t.Errorf("%s after a scan from %s: got %v, want %v", c.client, c.scanner, got, c.want)
		}
	}
	//A private address is not banned, but a scanner behind it is still refused
	if !p.ShouldBlock(request("/", "norma/0.4"), "172.17.0.1") || p.ShouldBlock(request("/", browser), "172.17.0.1") {
		t.Error("only the scanner request of a private address must be blocked")
	}
	if p.ShouldBlock(request("/", "norma/0.4"), "203.0.113.9") {
		t.Error("exempt address blocked")
	}
}

func TestPreviewAndDisabled(t *testing.T) {
	p, _, logs := newTestProtector(t, func(s *Settings) { s.Preview = true })
	scan(p, "198.51.100.1", 20, 404)
	for i := 0; i < 5; i++ {
		if p.ShouldBlock(request("/", "norma/0.4"), "198.51.100.2") || p.ShouldBlock(request("/", browser), "198.51.100.1") {
			t.Fatal("blocked in preview")
		}
	}
	if len(*logs) != 2 || len(p.Bans()) != 2 {
		t.Fatalf("want each source once, got %v", *logs)
	}

	settings := p.Settings()
	settings.Preview = false
	if err := p.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if p.ShouldBlock(request("/", browser), "198.51.100.1") {
		t.Error("ban of the preview was enforced")
	}

	settings.Enabled = false
	if err := p.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	scan(p, "198.51.100.1", 20, 404)
	if p.ShouldBlock(request("/", "norma/0.4"), "198.51.100.1") || len(p.Bans()) != 0 {
		t.Error("active while disabled")
	}
}

func TestInvalidSettings(t *testing.T) {
	p, _, _ := newTestProtector(t, nil)
	for name, change := range map[string]func(*Settings){
		"paths":  func(s *Settings) { s.MaxFailedPaths = 0 },
		"window": func(s *Settings) { s.WindowSeconds = 0 },
		"ban":    func(s *Settings) { s.BanMinutes = -1 },
		"ip":     func(s *Settings) { s.ExemptIPs = []string{"office"} },
		"baits":  func(s *Settings) { s.MaxBaitPaths = 0 },
		"home":   func(s *Settings) { s.BaitPaths = []string{"/"} },
		"url":    func(s *Settings) { s.BaitPaths = []string{"https://a.local/x"} },
		"query":  func(s *Settings) { s.BaitPaths = []string{"/x?a=1"} },
		"star":   func(s *Settings) { s.BaitPaths = []string{"/old/*"} },
		"range":  func(s *Settings) { s.ExemptIPs = []string{"203.0.113.0/33"} },
	} {
		settings := DefaultSettings()
		change(&settings)
		if p.SetSettings(settings) == nil {
			t.Errorf("invalid %s accepted", name)
		}
	}
	if !p.Settings().Enabled {
		t.Error("settings changed by a rejected update")
	}
}

func TestLimitsAndConcurrency(t *testing.T) {
	p, _, _ := newTestProtector(t, func(s *Settings) { s.MaxFailedPaths = 5 })
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 3000; i++ {
				ip := fmt.Sprintf("100.%d.%d.%d", 100+worker, i/250, i%250)
				p.ObserveResponse(request("/x", browser), "test.local", ip, 404)
				p.ShouldBlock(request("/", "norma/0.4"), ip)
			}
		}()
	}
	wg.Wait()
	if len(p.failed) > maxTrackedSources || len(p.bans) > maxBans {
		t.Errorf("limits exceeded: %d sources, %d bans", len(p.failed), len(p.bans))
	}
}

// The default settings must notice an AI agent, which sends up to 14 requests and
// then waits for its model, even if only half of its requests fail
func TestDefaultsCatchSlowAgent(t *testing.T) {
	p, now, _ := newTestProtector(t, func(s *Settings) { *s = DefaultSettings(); s.Enabled = true })
	const ip = "198.51.100.1"
	for i := 0; i < 100; i++ {
		*now = now.Add(time.Second)
		if i%7 == 0 {
			*now = now.Add(31 * time.Second)
		}
		if p.ShouldBlock(request("/", browser), ip) {
			return
		}
		status := http.StatusOK
		if i%2 == 0 {
			status = http.StatusNotFound
		}
		p.ObserveResponse(request(fmt.Sprintf("/guess-%d", i), browser), "test.local", ip, status)
	}
	t.Error("slow agent not banned within 100 requests")
}

func TestBaitPaths(t *testing.T) {
	for path := range builtinBaitPaths {
		if path != strings.ToLower(path) {
			t.Errorf("%s can never match, it must be lowercase", path)
		}
	}
	for _, c := range []struct {
		name   string
		paths  []string
		status int
		want   bool
	}{
		{"two different files", []string{"/.git/HEAD", "/.env"}, 404, true},
		{"refused by a WAF rule", []string{"/.git/config", "/.ENV"}, 403, true},
		{"same file again", []string{"/.env", "/.env", "/.env?a=1"}, 404, false},
		{"one file", []string{"/.env", "/favicon.ico", "/robots.txt"}, 404, false},
		{"files that exist", []string{"/.git/config", "/.env"}, 200, false},
		{"APIs of admin services", []string{"/containers/json", "/_cat/indices?v"}, 404, true},
		{"debug pages", []string{"/telescope/requests", "/.env.save"}, 404, true},
		{"host that is a Docker API", []string{"/containers/json", "/images/json"}, 200, false},
		{"files in a synced folder", []string{"/dav/project/.git/config", "/dav/project/.env"}, 404, false},
	} {
		p, _, _ := newTestProtector(t, nil)
		for _, path := range c.paths {
			p.ObserveResponse(request(path, browser), "test.local", "198.51.100.1", c.status)
		}
		if got := p.ShouldBlock(request("/", browser), "198.51.100.1"); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCustomBaitPaths(t *testing.T) {
	const ip = "198.51.100.1"
	p, _, _ := newTestProtector(t, func(s *Settings) {
		s.MaxBaitPaths = 1
		s.BaitPaths = []string{" Backup.zip ", "/backup.zip", "", "/.env", "/Old/Admin"}
	})
	if got := strings.Join(p.Settings().BaitPaths, " "); got != "/backup.zip /old/admin" {
		t.Errorf("paths not normalized: %s", got)
	}
	p.ObserveResponse(request("/old/admin/x", browser), "test.local", ip, 404)
	if p.ShouldBlock(request("/", browser), ip) {
		t.Error("banned for a path that is not a trap")
	}
	p.ObserveResponse(request("/OLD/admin", browser), "test.local", ip, 404)
	if !p.ShouldBlock(request("/", browser), ip) {
		t.Error("custom trap path ignored")
	}
}

func TestBanClient(t *testing.T) {
	p, _, _ := newTestProtector(t, func(s *Settings) { s.ExemptIPs = []string{"203.0.113.0/24"} })
	for _, ip := range []string{"203.0.113.9", "192.168.1.5", "nonsense"} {
		if p.BanClient(ip) == nil {
			t.Errorf("%s must not be bannable", ip)
		}
	}
	if err := p.BanClient("198.51.100.1"); err != nil || !p.ShouldBlock(request("/", browser), "198.51.100.1") {
		t.Errorf("client not banned: %v", err)
	}
	settings := p.Settings()
	settings.Preview = true
	if err := p.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if p.BanClient("198.51.100.1") == nil {
		t.Error("a ban that is not enforced must be refused")
	}
}
