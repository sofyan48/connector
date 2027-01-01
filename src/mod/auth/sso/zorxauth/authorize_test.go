package zorxauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAuthorizeLogin(t *testing.T) {
	ar, gs := newTestGateway(t)
	alice, _ := ar.getUserByUsername("alice")
	alice.PasswordHash = legacyPasswordHash("secret")
	alice.AllowedHosts = []string{"other.example.com"} //The handler decides, not the hosts
	ar.saveUser(alice, "alice")

	get := func(target string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		gs.mux.ServeHTTP(w, r)
		return w
	}
	const target = AuthorizePath + "?client_id=a&state=b%26c"
	if w := get(target, nil); w.Code != http.StatusNotFound {
		t.Errorf("without handler: got %d", w.Code)
	}
	ar.SetAuthorizeHandler(func(w http.ResponseWriter, r *http.Request, userID string, username string) {
		w.Write([]byte(userID + " " + username + " " + r.URL.Query().Get("state")))
	})

	//Signed out: login page, login, back to the consent page
	location, _ := url.Parse(get(target, nil).Header().Get("Location"))
	if location.Path != "/" || location.Query().Get("redirect") != target {
		t.Fatalf("unexpected login redirect %s", location)
	}
	w := postLogin(gs, "/login", "203.0.113.7", url.Values{"username": {"alice"}, "password": {"secret"}, "redirect": {target}})
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"redirectTarget":"/oauth/authorize?client_id=a`) || strings.Contains(w.Body.String(), "sessionSetURL") {
		t.Fatalf("unexpected login answer %d %s", w.Code, w.Body)
	}
	cookies := w.Result().Cookies()
	if w := get(target, cookies); w.Body.String() != "alice-id alice b&c" {
		t.Errorf("unexpected consent page %d %s", w.Code, w.Body)
	}
	if w := get(location.String(), cookies); w.Header().Get("Location") != target {
		t.Errorf("login page while signed in: got %s", w.Header().Get("Location"))
	}
}

func TestGatewayTarget(t *testing.T) {
	for redirect, want := range map[string]string{
		"/":                               "/user",
		AuthorizePath + "?a=b":            AuthorizePath + "?a=b",
		"https://app.example.com/":        "",
		"//evil.example/oauth/authorize?": "",
		"/oauth/authorize.evil?":          "",
	} {
		if got := gatewayTarget(redirect); got != want {
			t.Errorf("%q: got %q, want %q", redirect, got, want)
		}
	}
}

func TestMayOpenHost(t *testing.T) {
	ar, _ := newTestGateway(t)
	alice, _ := ar.getUserByUsername("alice")
	alice.AllowedHosts = []string{"app.example.com"}
	ar.saveUser(alice, "alice")
	if !ar.MayOpenHost(alice.ID, "app.example.com") || ar.MayOpenHost(alice.ID, "mcp.example.com") || ar.MayOpenHost("unknown", "app.example.com") {
		t.Error("only alice may open app.example.com")
	}
}
