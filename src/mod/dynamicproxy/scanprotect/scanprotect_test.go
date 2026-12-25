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
	p := New(func(message string) {
		logMutex.Lock()
		defer logMutex.Unlock()
		*logs = append(*logs, message)
	})
	p.now = func() time.Time { return now }
	settings := DefaultSettings()
	settings.Enabled = true
	settings.MaxFailedPaths = 10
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
		"Mozilla/5.0 (X11; Linux x86_64) artex-i28722": true,
		"Mozilla/5.0 (compatible; artx-security)":      true,
		browser:              false,
		"curl/8.7.1":         false,
		"":                   false,
		"BRTEX/2.0":          false,
		"stryx-verify/1.0":   false,
		"SmartExplorer/1.0":  false,
		"Paranorma/1.0":      false,
		"Mozilla/5.0 Vartex": false,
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
