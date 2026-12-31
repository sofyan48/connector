package scanprotect

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

const attacker = "198.51.100.1"

// The console answers every script with status 200, so only what is sent can reveal the attacker
func TestScriptConsole(t *testing.T) {
	send := func(p *Protector, ip string, script string) string {
		return p.CheckBody(request("/scriptText?script="+url.QueryEscape(script), "curl/8"), ip, nil)
	}
	p, now, logs := newTestProtector(t, nil)
	for i := range 50 {
		if send(p, "198.51.100.2", "println(1)") != "" || send(p, "198.51.100.3", fmt.Sprintf("Jenkins.instance.getItem('job-%d').delete()", i)) != "" ||
			send(p, "10.0.0.1", fmt.Sprintf("println(%d)", i)) != "" {
			t.Fatal("administrator banned")
		}
	}
	for i := range 4 {
		if send(p, attacker, fmt.Sprintf("println('MARKER%d')", i)) != "" {
			t.Fatal("banned too early")
		}
	}
	*now = now.Add(61 * time.Second)
	for i := range 5 {
		if got := send(p, attacker, fmt.Sprintf("println('MARKER%d')", i)); (got == RuleBanned) != (i == 4) {
			t.Fatalf("script %d: got %q", i, got)
		}
	}
	if len(*logs) != 1 || !strings.Contains((*logs)[0], "5 different test scripts") {
		t.Errorf("got %v", *logs)
	}

	p, _, logs = newTestProtector(t, nil)
	if send(p, attacker, "println(new File('/etc/passwd').text)") != RuleBanned || !strings.Contains((*logs)[0], "the script sent to") {
		t.Errorf("script that reads accounts: %v", *logs)
	}

	p, _, logs = newTestProtector(t, func(s *Settings) { s.Preview = true })
	for i := range 6 {
		if send(p, attacker, fmt.Sprintf("println(%d)", i)) != "" {
			t.Fatal("blocked in preview")
		}
	}
	if len(*logs) != 1 {
		t.Errorf("want one ban in preview, got %v", *logs)
	}
	p, _, _ = newTestProtector(t, func(s *Settings) { s.Enabled = false })
	if send(p, attacker, "println(new File('/etc/passwd').text)") != "" {
		t.Error("blocked although it is off")
	}
}

func TestTraversalAndNestedSecrets(t *testing.T) {
	p, _, _ := newTestProtector(t, nil)
	if p.Check(request("/db/..%2f..%2fetc%2fpasswd", browser), attacker, false) != RuleBanned {
		t.Error("path traversal to a system file not rejected")
	}
	for name, test := range map[string]struct {
		paths  []string
		status int
		want   bool
	}{
		"encoded parent folders":  {[]string{"/%2e%2e/", "/..;/"}, 404, true},
		"plain parent folders":    {[]string{"/a/../x.css", "/b/../y.css"}, 404, false},
		"search for secret files": {[]string{"/backup/.env", "/backup/www/.env", "/backup/.ssh/id_rsa", "/backup/config.php.bak"}, 404, true},
		"the files exist":         {[]string{"/backup/.env", "/backup/www/.env", "/backup/.ssh/id_rsa", "/backup/config.php.bak"}, 200, false},
		"file sync":               {[]string{"/a/.env", "/b/.env", "/c/.env"}, 404, false},
		"Git client":              {[]string{"/r/.git/HEAD", "/r/.git/config", "/r/.git/index", "/r/.git/info/refs"}, 404, false},
	} {
		p, _, _ := newTestProtector(t, nil)
		for _, path := range test.paths {
			p.ObserveResponse(request(path, browser), "test.local", attacker, test.status)
		}
		if got := len(p.Bans()) == 1; got != test.want {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}
