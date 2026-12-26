package domainapi

import (
	"fmt"
	"strings"
	"testing"
)

func TestRedirects(tt *testing.T) {
	t := newAPITest(tt)
	t.backend.conflicts["admin.example.com"] = true
	for _, test := range []struct {
		method, path, body string
		code               int
		reason             string
	}{
		{"PUT", "redirects/admin.example.com", `{"target":"https://new.com"}`, 409, "conflict"},
		{"PUT", "redirects/edge.example.net", `{"target":"https://new.com"}`, 409, "conflict"},
		{"PUT", "redirects/*.old.com", `{"target":"https://new.com"}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", ``, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"new.com"}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"javascript:alert(1)"}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"https://user:pass@new.com"}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"https://OLD.com./path"}`, 400, "invalid_request"}, //Loop
		{"PUT", "redirects/old.com", `{"target":"https://new.com?a=1"}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"https://new.com","status_code":200}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"https://new.com/` + strings.Repeat("a", maxTargetLength) + `"}`, 400, "invalid_request"},
		{"PUT", "redirects/old.com", `{"target":"https://new.com","owner":"x"}`, 400, "invalid_request"},
		{"GET", "redirects/old.com", "", 404, "not_found"},
		{"DELETE", "redirects/old.com", "", 404, "not_found"},
		{"POST", "redirects/old.com", "", 405, "method_not_allowed"},
		{"PUT", "redirects/Old.com", `{"target":"https://new.com"}`, 201, ""},
		{"GET", "redirects/old.com", "", 200, ""},
	} {
		if code, _, reason := t.call(test.method, test.path, test.body); code != test.code || reason != test.reason {
			t.Errorf("%s %s %.80s: got %d %s", test.method, test.path, test.body, code, reason)
		}
	}
	if got, want := t.backend.redirects["old.com"], (Redirect{"old.com", "https://new.com", 307, true, true}); got != want {
		t.Errorf("got %+v", got)
	}

	//The administrator turned it off, a token must not turn it on again
	t.backend.redirects["old.com"] = Redirect{"old.com", "https://new.com", 307, true, false}
	if code, _, _ := t.call("PUT", "redirects/old.com", `{"target":"https://new.com/?a=1","status_code":301,"keep_path":false}`); code != 200 {
		t.Errorf("replaced: %d", code)
	}
	if got, want := t.backend.redirects["old.com"], (Redirect{"old.com", "https://new.com/?a=1", 301, false, false}); got != want {
		t.Errorf("got %+v", got)
	}

	settings := t.m.Settings()
	settings.Redirects = false
	t.m.SetSettings(settings)
	if code, _, reason := t.call("DELETE", "redirects/old.com", ""); code != 403 || reason != "redirects_disabled" {
		t.Errorf("not allowed: %d %s", code, reason)
	}
	settings.Redirects = true
	t.m.SetSettings(settings)
	if code, _, _ := t.call("DELETE", "redirects/old.com", ""); code != 204 || len(t.backend.redirects) != 0 {
		t.Errorf("removed: %d", code)
	}

	for i := range maxRedirects {
		domain := fmt.Sprintf("d%d.com", i)
		t.backend.redirects[domain] = Redirect{Domain: domain}
	}
	if _, _, err := t.m.SetRedirect(Redirect{Domain: "old.com", Target: "https://new.com", StatusCode: 307}); err != errRedirectLimit {
		t.Errorf("above the limit: %v", err)
	}
	if _, _, err := t.m.SetRedirect(Redirect{Domain: "d1.com", Target: "https://new.com", StatusCode: 307}); err != nil {
		t.Errorf("replaced at the limit: %v", err)
	}
}
