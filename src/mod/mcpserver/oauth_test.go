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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/apitoken"
)

type fakeSSO struct {
	users map[string]string
	url   string
	hosts map[string]string //Only host that a user may open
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

func (f *fakeSSO) MayOpenHost(id string, host string) bool {
	only, limited := f.hosts[id]
	return !limited || only == host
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
	test := &oauthTest{T: t, sso: &fakeSSO{users: map[string]string{"alice-id": "alice", "bob-id": "bob"}, url: "https://sso.example.com/oauth/authorize"}, now: time.Now()}
	test.use(s)
	test.reopen = func() *Server {
		test.use(reopen())
		return test.server
	}
	if err := s.SetSettings(Settings{Port: DefaultPort, OAuth: OAuthSettings{Enabled: true, PublicURL: testOrigin + "/mcp"}}); err != nil {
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

// Connections made before the token prefix changed keep working
func TestOAuthOldPrefix(tt *testing.T) {
	t := newOAuthTest(tt)
	t.exchange(t.code())
	oldAccess, oldRefresh := "zmcp_at_old", "zmcp_rt_old"
	for _, g := range t.server.oauth.grants {
		g.Access[0].Hash, g.Refresh[0].Hash = apitoken.Hash(oldAccess), apitoken.Hash(oldRefresh)
	}
	t.expect("old access token", oldAccess, 200)
	t.expect("old refresh token as access token", oldRefresh, 401)

	renewed := t.refresh(oldRefresh)
	if !strings.HasPrefix(renewed.Access, "cmcp_at_") || !strings.HasPrefix(renewed.Refresh, "cmcp_rt_") {
		t.Error("the new tokens do not have the new prefix")
	}
	t.expect("refreshed", renewed.Access, 200)
}

// Claude identifies itself, so the user does not have to enter a client ID
func TestOAuthClaudeClientID(tt *testing.T) {
	t := newOAuthTest(tt)
	w := httptest.NewRecorder()
	t.server.handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, testOrigin+authServerPath, nil))
	metadata := struct {
		Supported bool     `json:"client_id_metadata_document_supported"`
		Methods   []string `json:"token_endpoint_auth_methods_supported"`
	}{}
	if err := json.Unmarshal(w.Body.Bytes(), &metadata); err != nil || !metadata.Supported || !slices.Contains(metadata.Methods, "none") {
		t.Fatalf("Claude would ask for a client ID: %s", w.Body)
	}

	code := func() string {
		t.Helper()
		query := t.query()
		query.Set("client_id", claudeClientID)
		match := consentField.FindStringSubmatch(t.authorize(http.MethodGet, query, "alice-id").Body.String())
		if match == nil {
			t.Fatal("no consent page")
		}
		w := t.authorize(http.MethodPost, url.Values{"consent": {match[1]}, "decision": {"allow"}, "lifetime": {"30"}}, "alice-id")
		location, _ := url.Parse(w.Header().Get("Location"))
		return location.Query().Get("code")
	}
	exchange := func(clientID string) tokenAnswer {
		return t.token(url.Values{"client_id": {clientID}, "grant_type": {"authorization_code"}, "code": {code()},
			"redirect_uri": {oauthRedirectURI}, "code_verifier": {testVerifier}})
	}
	tokens := exchange(claudeClientID)
	t.expect("access token", tokens.Access, 200)
	tokens = t.token(url.Values{"client_id": {claudeClientID}, "grant_type": {"refresh_token"}, "refresh_token": {tokens.Refresh}})
	t.expect("refreshed", tokens.Access, 200)
	if got := exchange(t.server.ClientID()); got.Error != "invalid_grant" {
		t.Errorf("code of another client: got %+v", got)
	}

	//Only the document of Claude is accepted, and it cannot redirect elsewhere
	for key, value := range map[string]string{"client_id": "https://evil.example/client", "redirect_uri": "https://evil.example"} {
		query := t.query()
		query.Set("client_id", claudeClientID)
		query.Set(key, value)
		if w := t.authorize(http.MethodGet, query, "alice-id"); w.Code != 400 {
			t.Errorf("%s=%q: got %d", key, value, w.Code)
		}
	}
}

// Claude Code signs in through a random port on the machine of the user
func TestOAuthClaudeCode(tt *testing.T) {
	t := newOAuthTest(tt)
	open := func(clientID string, redirect string) *httptest.ResponseRecorder {
		query := t.query()
		query.Set("client_id", clientID)
		query.Set("redirect_uri", redirect)
		return t.authorize(http.MethodGet, query, "alice-id")
	}
	for _, origin := range []string{"http://localhost:3118", "http://127.0.0.1:65535", "http://localhost"} {
		redirect := origin + "/callback"
		page := open(claudeCodeClientID, redirect)
		match := consentField.FindStringSubmatch(page.Body.String())
		if match == nil || !strings.Contains(page.Body.String(), "Connect Claude Code") {
			t.Fatalf("%s: no consent page: %d %s", redirect, page.Code, page.Body)
		}
		//Browsers also apply form-action to the redirect
		if policy := page.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "form-action 'self' "+origin+";") {
			t.Errorf("%s: the browser would block the redirect: %s", redirect, policy)
		}
		w := t.authorize(http.MethodPost, url.Values{"consent": {match[1]}, "decision": {"allow"}, "lifetime": {"30"}}, "alice-id")
		location, _ := url.Parse(w.Header().Get("Location"))
		if w.Code != http.StatusSeeOther || !strings.HasPrefix(location.String(), redirect+"?") {
			t.Fatalf("unexpected redirect: %d %s", w.Code, location)
		}
		tokens := t.token(url.Values{"client_id": {claudeCodeClientID}, "grant_type": {"authorization_code"},
			"code": {location.Query().Get("code")}, "redirect_uri": {redirect}, "code_verifier": {testVerifier}})
		t.expect(redirect, tokens.Access, 200)
		tokens = t.token(url.Values{"client_id": {claudeCodeClientID}, "grant_type": {"refresh_token"}, "refresh_token": {tokens.Refresh}})
		t.expect(redirect+" refreshed", tokens.Access, 200)
	}

	for _, redirect := range []string{
		"", "https://evil.example/callback", "http://localhost.evil.example/callback", "http://localhost@evil.example/callback",
		"http://a@localhost:3118/callback", "http://localhost:3118/other", "http://localhost:3118/callback?x", "http://localhost:3118/callback#x",
		"http://localhost:99999/callback", "http://localhost:/callback", "https://localhost:3118/callback", "http://192.168.1.2:3118/callback", oauthRedirectURI,
	} {
		if w := open(claudeCodeClientID, redirect); w.Code != 400 {
			t.Errorf("redirect %q: got %d", redirect, w.Code)
		}
	}
	for _, clientID := range []string{claudeClientID, t.server.ClientID()} {
		if w := open(clientID, "http://localhost:3118/callback"); w.Code != 400 {
			t.Errorf("client %q can redirect to localhost: got %d", clientID, w.Code)
		}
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
	t.sso.hosts = map[string]string{"alice-id": "app.example.com"}
	t.expect("user limited to another host", tokens.Access, 401)
	t.sso.hosts = nil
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
	t.sso.hosts = map[string]string{"bob-id": "app.example.com"}
	if w := t.authorize(http.MethodGet, t.query(), "bob-id"); w.Code != 403 || strings.Contains(w.Body.String(), "consent\"") {
		t.Errorf("user who is not allowed: got %d", w.Code)
	}
	t.sso.hosts = nil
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

func TestOAuthAllowedHosts(t *testing.T) {
	test := newOAuthTest(t)
	test.sso.hosts = map[string]string{"alice-id": "app.example.com"}
	settings := OAuthSettings{Enabled: true, PublicURL: testOrigin}
	for id, want := range map[string]bool{"alice-id": false, "bob-id": true, "deleted-id": false} {
		if _, got := test.server.oauth.userAllowed(settings, id); got != want {
			t.Errorf("%s: got %v", id, got)
		}
	}
}
