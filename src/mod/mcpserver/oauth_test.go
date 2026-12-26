package mcpserver

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

type fakeSSO struct {
	users map[string]string
	url   string
}

func (f *fakeSSO) AuthorizeURL() (string, error) {
	if f.url == "" {
		return "", errors.New("disabled")
	}
	return f.url, nil
}

func (f *fakeSSO) UsernameOf(id string) (string, bool) {
	name, ok := f.users[id]
	return name, ok
}

const (
	testVerifier = "a-verifier-that-is-long-enough-for-the-specification"
	testOrigin   = "https://mcp.example.com"
)

type oauthTest struct {
	*testing.T
	server *Server
	sso    *fakeSSO
	now    time.Time
	reopen func() *Server
}

func newOAuthTest(t *testing.T) *oauthTest {
	s, reopen := newTestServer(t)
	test := &oauthTest{T: t, sso: &fakeSSO{map[string]string{"alice-id": "alice", "bob-id": "bob"}, "https://sso.example.com/oauth/authorize"}, now: time.Now()}
	test.use(s)
	test.reopen = func() *Server {
		test.use(reopen())
		return test.server
	}
	if err := s.SetSettings(Settings{Port: DefaultPort, OAuth: OAuthSettings{Enabled: true, PublicURL: testOrigin + "/mcp", UserIDs: []string{"alice-id"}}}); err != nil {
		t.Fatal(err)
	}
	return test
}

func (t *oauthTest) use(s *Server) {
	s.options.SSO, s.oauth.sso = t.sso, t.sso
	s.oauth.now = func() time.Time { return t.now }
	t.server = s
}

func (t *oauthTest) query() url.Values {
	challenge := sha256.Sum256([]byte(testVerifier))
	return url.Values{
		"client_id": {t.server.ClientID()}, "redirect_uri": {oauthRedirectURI}, "response_type": {"code"}, "state": {"st&te"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
		"resource": {testOrigin + "/mcp"}, "scope": {"connector:read"},
	}
}

func (t *oauthTest) authorize(method string, values url.Values, userID string) *httptest.ResponseRecorder {
	target, body := "/oauth/authorize", ""
	if method == http.MethodGet {
		target += "?" + values.Encode()
	} else {
		body = values.Encode()
	}
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	t.server.ServeAuthorize(w, r, userID, t.sso.users[userID])
	return w
}

var consentField = regexp.MustCompile(`name="consent" value="([^"]+)"`)

func (t *oauthTest) consentToken() string {
	t.Helper()
	w := t.authorize(http.MethodGet, t.query(), "alice-id")
	match := consentField.FindStringSubmatch(w.Body.String())
	if w.Code != 200 || match == nil {
		t.Fatalf("no consent page: %d %s", w.Code, w.Body)
	}
	return match[1]
}

func (t *oauthTest) code() string {
	t.Helper()
	return t.codeFor("30")
}

func (t *oauthTest) codeFor(lifetime string) string {
	t.Helper()
	w := t.authorize(http.MethodPost, url.Values{"consent": {t.consentToken()}, "decision": {"allow"}, "lifetime": {lifetime}}, "alice-id")
	location, _ := url.Parse(w.Header().Get("Location"))
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(location.String(), oauthRedirectURI+"?") ||
		location.Query().Get("state") != "st&te" || location.Query().Get("iss") != testOrigin {
		t.Fatalf("unexpected redirect: %d %s", w.Code, location)
	}
	return location.Query().Get("code")
}

type tokenAnswer struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Error   string `json:"error"`
	Expires int    `json:"expires_in"`
}

func (t *oauthTest) token(form url.Values) tokenAnswer {
	t.Helper()
	if !form.Has("client_id") {
		form.Set("client_id", t.server.ClientID())
	}
	r := httptest.NewRequest(http.MethodPost, testOrigin+tokenPath, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	t.server.handler.ServeHTTP(w, r)
	answer := tokenAnswer{}
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || (w.Code == 200) != (answer.Error == "") {
		t.Fatalf("unexpected answer: %d %s", w.Code, w.Body)
	}
	return answer
}

func (t *oauthTest) exchange(code string) tokenAnswer {
	t.Helper()
	return t.token(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {oauthRedirectURI}, "code_verifier": {testVerifier}})
}

func (t *oauthTest) refresh(token string) tokenAnswer {
	t.Helper()
	return t.token(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}})
}

func (t *oauthTest) expect(name string, access string, want int) {
	t.Helper()
	if got := request(t.server, EndpointPath, map[string]string{"Authorization": "Bearer " + access}); got != want {
		t.Errorf("%s: got %d, want %d", name, got, want)
	}
}

func TestOAuthFlow(tt *testing.T) {
	t := newOAuthTest(tt)
	first := t.exchange(t.code())
	t.expect("access token", first.Access, 200)
	t.expect("refresh token as access token", first.Refresh, 401)

	t.now = t.now.Add(accessTokenLifetime)
	t.expect("expired", first.Access, 401)
	second := t.refresh(first.Refresh)
	t.expect("refreshed", second.Access, 200)
	if again := t.refresh(first.Refresh); again.Error != "" {
		t.Error("retry within the grace period rejected")
	}

	t.reopen() //Connections are kept
	t.expect("after restart", second.Access, 200)

	t.now = t.now.Add(refreshReuseGrace + time.Second)
	if stolen := t.refresh(first.Refresh); stolen.Error != "invalid_grant" {
		t.Errorf("old refresh token: %+v", stolen)
	}
	t.expect("after reuse", second.Access, 401)
	if after := t.refresh(second.Refresh); after.Error != "invalid_grant" || len(t.server.Connections()) != 0 {
		t.Error("connection not revoked after the reuse of a refresh token")
	}
}

func TestOAuthRevocation(tt *testing.T) {
	t := newOAuthTest(tt)
	tokens := t.exchange(t.code())
	connections := t.server.Connections()
	if len(connections) != 1 || connections[0].Username != "alice" {
		t.Fatalf("unexpected connections %+v", connections)
	}

	delete(t.sso.users, "alice-id")
	t.expect("deleted user", tokens.Access, 401)
	if t.refresh(tokens.Refresh).Error != "invalid_grant" {
		t.Error("deleted user can refresh")
	}
	t.sso.users["alice-id"] = "alice"
	t.expect("restored user", tokens.Access, 200)

	settings := t.server.Settings()
	removed := settings
	removed.OAuth.UserIDs = nil
	t.server.SetSettings(removed)
	t.expect("user no longer allowed", tokens.Access, 401)
	disabled := settings
	disabled.OAuth.Enabled = false
	t.server.SetSettings(disabled)
	t.expect("OAuth disabled", tokens.Access, 401)
	if got := request(t.server, tokenPath, nil); got != 404 {
		t.Errorf("token endpoint while disabled: got %d", got)
	}
	t.server.SetSettings(settings)
	t.expect("enabled again", tokens.Access, 200)

	if err := t.server.RevokeConnection(connections[0].ID); err != nil {
		t.Fatal(err)
	}
	t.expect("revoked", tokens.Access, 401)
	if t.refresh(tokens.Refresh).Error != "invalid_grant" {
		t.Error("revoked connection can refresh")
	}
}

func TestOAuthCodes(tt *testing.T) {
	t := newOAuthTest(tt)
	form := func(key string, value string) url.Values {
		values := url.Values{"grant_type": {"authorization_code"}, "code": {t.code()}, "redirect_uri": {oauthRedirectURI}, "code_verifier": {testVerifier}}
		values.Set(key, value)
		return values
	}
	for _, test := range []struct{ key, value, want string }{
		{"code_verifier", "wrong", "invalid_grant"},
		{"code_verifier", "", "invalid_grant"},
		{"redirect_uri", "https://evil.example", "invalid_grant"},
		{"code", "wrong", "invalid_grant"},
		{"client_id", "wrong", "invalid_client"},
		{"resource", "https://other.example/mcp", "invalid_target"},
		{"grant_type", "client_credentials", "unsupported_grant_type"},
	} {
		if got := t.token(form(test.key, test.value)); got.Error != test.want {
			t.Errorf("%s=%q: got %+v", test.key, test.value, got)
		}
	}

	code := t.code()
	tokens := t.exchange(code)
	t.expect("first use", tokens.Access, 200)
	if t.exchange(code).Error != "invalid_grant" {
		t.Error("code accepted twice")
	}
	t.expect("after the code was used twice", tokens.Access, 401)

	code = t.code()
	t.now = t.now.Add(codeLifetime)
	if t.exchange(code).Error != "invalid_grant" {
		t.Error("expired code accepted")
	}
}

func TestOAuthConsent(tt *testing.T) {
	t := newOAuthTest(tt)
	if w := t.authorize(http.MethodGet, t.query(), "bob-id"); w.Code != 403 || strings.Contains(w.Body.String(), "consent\"") {
		t.Errorf("user who is not allowed: got %d", w.Code)
	}
	for _, test := range []struct {
		key, value string
		redirect   string //Error sent to the client, or empty if it must not be redirected
	}{
		{"client_id", "wrong", ""},
		{"redirect_uri", "https://evil.example", ""},
		{"redirect_uri", oauthRedirectURI + "/../x", ""},
		{"response_type", "token", "unsupported_response_type"},
		{"code_challenge_method", "plain", "invalid_request"},
		{"code_challenge", "", "invalid_request"},
		{"resource", "https://other.example", "invalid_target"},
	} {
		query := t.query()
		query.Set(test.key, test.value)
		w := t.authorize(http.MethodGet, query, "alice-id")
		location, _ := url.Parse(w.Header().Get("Location"))
		if location.Query().Get("error") != test.redirect || (test.redirect == "") != (w.Code == 400) {
			t.Errorf("%s=%q: got %d %s", test.key, test.value, w.Code, location)
		}
	}

	w := t.authorize(http.MethodGet, t.query(), "alice-id")
	if w.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("the consent page can be framed")
	}
	allow := func(token string, user string) *httptest.ResponseRecorder {
		return t.authorize(http.MethodPost, url.Values{"consent": {token}, "decision": {"allow"}, "lifetime": {"30"}}, user)
	}
	if w := allow("forged", "alice-id"); w.Code != 400 {
		t.Errorf("forged consent: got %d", w.Code)
	}
	settings := t.server.Settings()
	settings.OAuth.UserIDs = []string{"alice-id", "bob-id"}
	t.server.SetSettings(settings)
	token := t.consentToken()
	if w := allow(token, "bob-id"); w.Code != 400 {
		t.Errorf("consent of another user: got %d", w.Code)
	}
	if w := allow(token, "alice-id"); w.Code != 303 {
		t.Errorf("consent: got %d", w.Code)
	}
	if w := allow(token, "alice-id"); w.Code != 400 {
		t.Errorf("consent used twice: got %d", w.Code)
	}
	w = t.authorize(http.MethodPost, url.Values{"consent": {t.consentToken()}, "decision": {"deny"}}, "alice-id")
	if location := w.Header().Get("Location"); !strings.Contains(location, "error=access_denied") || strings.Contains(location, "code=") {
		t.Errorf("denied: got %s", location)
	}
}

func TestOAuthMetadataAndSettings(tt *testing.T) {
	t := newOAuthTest(tt)
	get := func(path string) (int, map[string]any) {
		w := httptest.NewRecorder()
		t.server.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, testOrigin+path, nil))
		values := map[string]any{}
		json.Unmarshal(w.Body.Bytes(), &values)
		return w.Code, values
	}
	w := httptest.NewRecorder()
	t.server.handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, testOrigin+EndpointPath, nil))
	if want := `resource_metadata="` + testOrigin + `/.well-known/oauth-protected-resource/mcp"`; !strings.Contains(w.Header().Get("WWW-Authenticate"), want) {
		t.Errorf("unexpected challenge %q", w.Header().Get("WWW-Authenticate"))
	}
	if code, values := get("/.well-known/oauth-protected-resource/mcp"); code != 200 || values["resource"] != testOrigin+"/mcp" {
		t.Errorf("unexpected resource metadata %d %v", code, values)
	}
	if code, values := get(authServerPath); code != 200 || values["issuer"] != testOrigin || values["authorization_endpoint"] != t.sso.url {
		t.Errorf("unexpected server metadata %d %v", code, values)
	}

	settings := t.server.Settings()
	for _, publicURL := range []string{"", "http://mcp.example.com", "https://", "https://a@mcp.example.com", "https://mcp.example.com/other", "https://mcp.example.com?x"} {
		settings.OAuth.PublicURL = publicURL
		if t.server.SetSettings(settings) == nil {
			t.Errorf("public URL %q accepted", publicURL)
		}
	}
	settings.OAuth.PublicURL = testOrigin
	for _, ssoURL := range []string{"", "http://sso.example.com/oauth/authorize"} {
		t.sso.url = ssoURL
		if t.server.SetSettings(settings) == nil {
			t.Errorf("enabled with sign in URL %q", ssoURL)
		}
	}
}

func TestOAuthLifetime(tt *testing.T) {
	t := newOAuthTest(tt)
	tokens := t.exchange(t.codeFor("1"))
	end := t.now.Add(24 * time.Hour)
	if got := t.server.Connections()[0]; got.Ends != end.Unix() || got.Expires != end.Unix() || tokens.Expires != 3600 {
		t.Errorf("unexpected connection %+v, expires in %d", got, tokens.Expires)
	}
	t.now = end.Add(-10 * time.Minute)
	t.reopen() //The end is kept
	tokens = t.refresh(tokens.Refresh)
	if tokens.Expires != 600 || t.server.Connections()[0].Ends != end.Unix() {
		t.Errorf("refreshing moved the end, expires in %d", tokens.Expires)
	}
	t.now = end.Add(-time.Second)
	t.expect("before the end", tokens.Access, 200)
	t.now = end
	t.expect("after the end", tokens.Access, 401)
	if t.refresh(tokens.Refresh).Error != "invalid_grant" || len(t.server.Connections()) != 0 {
		t.Error("connection continues after its end")
	}

	//Renewed for as long as it is used, but not longer
	tokens = t.exchange(t.codeFor("renew"))
	for range 10 {
		t.now = t.now.Add(refreshTokenLifetime - time.Hour)
		if tokens = t.refresh(tokens.Refresh); tokens.Error != "" {
			t.Fatal("connection was not renewed")
		}
	}
	if got := t.server.Connections()[0].Ends; got != 0 {
		t.Errorf("renewed connection ends at %d", got)
	}
	t.now = t.now.Add(refreshTokenLifetime)
	if t.refresh(tokens.Refresh).Error != "invalid_grant" {
		t.Error("unused connection was renewed")
	}

	for _, lifetime := range []string{"", "0", "-1", "3650", "RENEW", "30 "} {
		w := t.authorize(http.MethodPost, url.Values{"consent": {t.consentToken()}, "decision": {"allow"}, "lifetime": {lifetime}}, "alice-id")
		if w.Code != 400 || w.Header().Get("Location") != "" {
			t.Errorf("lifetime %q: got %d", lifetime, w.Code)
		}
	}
}
