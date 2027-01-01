package mcpserver

/*
	oauth.go

	A small OAuth 2.1 authorization server, so users can connect Claude by signing in.

	It only supports what the connector needs: the authorization code grant with
	PKCE (S256) and rotating refresh tokens, for public clients that may only redirect
	to Claude, or to the own machine of the user for Claude Code. Both identify themselves
	with the URL of their client ID metadata document, so users have nothing to enter. A client ID that is created here can be entered
	instead. There is no dynamic client registration.

	The consent page is served by the ZorxAuth gateway to a signed in user, on its own
	domain. The metadata and token endpoints are on the domain of the MCP endpoint,
	where only the servers of Anthropic need access.

	The user chooses on the consent page how long the connection lasts. That end is part
	of the connection, so refreshing cannot move it.

	Tokens are random and only their hashes are stored.
*/

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/apitoken"
	"golang.org/x/time/rate"
)

const (
	oauthScope       = "connector:read"
	oauthRedirectURI = "https://claude.ai/api/mcp/auth_callback"
	//Client ID metadata documents of Claude and Claude Code. No others are accepted and their
	//redirect URIs are known, see validRedirect, so the documents are never fetched
	claudeClientID     = "https://claude.ai/oauth/mcp-oauth-client-metadata"
	claudeCodeClientID = "https://claude.ai/oauth/claude-code-client-metadata"

	protectedResourcePath = "/.well-known/oauth-protected-resource"
	authServerPath        = "/.well-known/oauth-authorization-server"
	tokenPath             = "/oauth/token"

	accessTokenPrefix  = "cmcp_at_"
	refreshTokenPrefix = "cmcp_rt_"

	accessTokenLifetime  = time.Hour
	refreshTokenLifetime = 30 * 24 * time.Hour
	codeLifetime         = time.Minute
	consentLifetime      = 10 * time.Minute
	//A client that lost the answer, or refreshed twice at once, may use a refresh token again
	refreshReuseGrace = time.Minute

	maxGrants          = 1000
	maxPending         = 1000 //Consent pages and codes in memory
	maxTokensPerGrant  = 100  //Refresh and access tokens each
	maxStateParamBytes = 4096
)

// lifetimeOption is how long a user can let a connection last
type lifetimeOption struct {
	Value    string
	Label    string
	Duration time.Duration //0 to renew it for as long as it is used
	Default  bool
}

var lifetimeOptions = []lifetimeOption{
	{Value: "1", Label: "1 day", Duration: 24 * time.Hour},
	{Value: "7", Label: "7 days", Duration: 7 * 24 * time.Hour},
	{Value: "30", Label: "30 days", Duration: 30 * 24 * time.Hour, Default: true},
	{Value: "90", Label: "90 days", Duration: 90 * 24 * time.Hour},
	{Value: "renew", Label: "Until disconnected (renews automatically)"},
}

// OAuthSettings of the endpoint
type OAuthSettings struct {
	Enabled   bool
	PublicURL string //Origin of the MCP endpoint, e.g. https://mcp.example.com
}

// SSO is what is needed of ZorxAuth
type SSO interface {
	AuthorizeURL() (string, error)
	UsernameOf(userID string) (string, bool)
	MayOpenHost(userID string, host string) bool
}

type issuedToken struct {
	Hash    string
	Expires time.Time
	Used    time.Time //When a refresh token was used first, else zero
}

// grant is one connection a user consented to
type grant struct {
	ID       string
	UserID   string
	Created  time.Time
	LastUsed time.Time
	Ends     time.Time //No token is valid after this. Zero if it renews for as long as it is used
	Access   []issuedToken
	Refresh  []issuedToken
}

// GrantInfo describes a connection without its tokens
type GrantInfo struct {
	ID       string
	Username string
	Created  int64
	LastUsed int64
	Expires  int64 //If it is not used until then
	Ends     int64 //Even if it is used, 0 if it renews automatically
}

type authorizeRequest struct {
	ClientID    string
	RedirectURI string
	State       string
	Challenge   string
}

type pendingConsent struct {
	request authorizeRequest
	userID  string
	expires time.Time
}

type pendingCode struct {
	pendingConsent
	ends    time.Time //Of the connection, zero if it renews automatically
	grantID string    //Set once the code was used
}

type oauthServer struct {
	sso      SSO
	settings func() OAuthSettings
	log      func(message string, err error)
	save     func([]*grant) error
	now      func() time.Time

	mutex    sync.Mutex
	clientID string
	grants   map[string]*grant
	consents map[string]pendingConsent //By hash of the form token
	codes    map[string]pendingCode    //By hash
	limiters map[string]*rate.Limiter  //By user
}

func newSecret(prefix string) string {
	random := make([]byte, 32)
	rand.Read(random) //Never fails, see its documentation
	return prefix + base64.RawURLEncoding.EncodeToString(random)
}

// normalizePublicURL returns the origin of a URL. The path of the endpoint may be included
func normalizePublicURL(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" ||
		(parsed.Path != "" && parsed.Path != "/" && parsed.Path != EndpointPath) {
		return "", errors.New("the public URL must look like https://mcp.example.com")
	}
	return "https://" + strings.ToLower(parsed.Host), nil
}

func oauthError(w http.ResponseWriter, status int, code string, description string) {
	writeJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	js, _ := json.Marshal(value)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(js)
}

// register adds the endpoints on the domain of the MCP endpoint
func (o *oauthServer) register(mux *http.ServeMux) {
	ifEnabled := func(handler func(http.ResponseWriter, *http.Request, OAuthSettings)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			settings := o.settings()
			if !settings.Enabled {
				http.NotFound(w, r)
				return
			}
			handler(w, r, settings)
		}
	}
	mux.HandleFunc("GET "+protectedResourcePath, ifEnabled(o.serveResourceMetadata))
	mux.HandleFunc("GET "+protectedResourcePath+EndpointPath, ifEnabled(o.serveResourceMetadata))
	mux.HandleFunc("GET "+authServerPath, ifEnabled(o.serveServerMetadata))
	mux.HandleFunc("POST "+tokenPath, ifEnabled(o.serveToken))
}

func (o *oauthServer) serveResourceMetadata(w http.ResponseWriter, r *http.Request, settings OAuthSettings) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 settings.PublicURL + EndpointPath,
		"authorization_servers":    []string{settings.PublicURL},
		"scopes_supported":         []string{oauthScope},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "Connector",
	})
}

func (o *oauthServer) serveServerMetadata(w http.ResponseWriter, r *http.Request, settings OAuthSettings) {
	authorizeURL, err := o.sso.AuthorizeURL()
	if err != nil {
		o.log("OAuth is not available", err)
		http.Error(w, "503 - Sign in is not available", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         settings.PublicURL,
		"authorization_endpoint":                         authorizeURL,
		"token_endpoint":                                 settings.PublicURL + tokenPath,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"scopes_supported":                               []string{oauthScope},
		"authorization_response_iss_parameter_supported": true,
		"client_id_metadata_document_supported":          true,
	})
}

/*
	Consent page
*/

var consentPage = template.Must(template.New("consent").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} - Connector</title>
<style>
:root { color-scheme: light dark; }
body { font-family: system-ui, sans-serif; margin: 0; min-height: 100vh; display: flex; align-items: center; justify-content: center; }
main { max-width: 26em; padding: 2em; line-height: 1.5; }
h1 { font-size: 1.4em; margin: 0 0 0.6em; }
code { word-break: break-all; }
label { display: block; font-weight: 600; margin-bottom: 0.3em; }
select { font: inherit; width: 100%; padding: 0.5em; }
small { display: block; margin-top: 0.5em; }
button { font: inherit; padding: 0.6em 1.4em; margin: 1em 0.5em 0 0; border: 1px solid #888; border-radius: 0.4em; cursor: pointer; }
button.allow { background: #1d6fd1; border-color: #1d6fd1; color: white; }
</style>
</head>
<body>
<main>
<h1>{{.Title}}</h1>
{{if .Token}}
<p>Signed in as <b>{{.Username}}</b>. {{.Client}} will be able to read from <code>{{.Resource}}</code>:</p>
<ul>
<li>Proxy hosts and the addresses of their upstreams</li>
<li>Traffic, uptime and security events</li>
</ul>
<p>It cannot change anything. Only allow this if you are connecting {{.Client}} right now{{if .Local}} on this computer{{end}}.</p>
<form method="post" action="{{.Action}}">
<input type="hidden" name="consent" value="{{.Token}}">
<label for="lifetime">Stay connected for</label>
<select id="lifetime" name="lifetime">
{{range .Lifetimes}}<option value="{{.Value}}"{{if .Default}} selected{{end}}>{{.Label}}</option>
{{end}}</select>
<small>After that, you have to sign in again. Any connection also ends after {{.IdleDays}} days without use, and can be disconnected on the MCP page of Connector.</small>
<button class="allow" name="decision" value="allow">Allow</button>
<button name="decision" value="deny">Deny</button>
</form>
{{else}}
<p>{{.Message}}</p>
{{end}}
</main>
</body>
</html>`))

type consentPageData struct {
	Title, Message, Username, Resource, Token, Action string

	Client      string //Name of the client
	Local       bool   //Whether the client runs on the machine of the user
	RedirectURI string //Where the answer is sent, must have been checked

	Lifetimes []lifetimeOption
	IdleDays  int
}

// formTarget returns the origin of the client as another source for form-action
func (d consentPageData) formTarget() string {
	redirect, err := url.Parse(d.RedirectURI)
	if err != nil || redirect.Host == "" {
		return ""
	}
	return " " + redirect.Scheme + "://" + redirect.Host
}

func servePage(w http.ResponseWriter, status int, data consentPageData) {
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	//form-action also applies to the redirect after the form was sent
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; "+
		"form-action 'self'"+data.formTarget()+"; frame-ancestors 'none'; base-uri 'none'")
	w.WriteHeader(status)
	consentPage.Execute(w, data)
}

func serveErrorPage(w http.ResponseWriter, status int, message string) {
	servePage(w, status, consentPageData{Title: "Unable to connect", Message: message})
}

// redirectToClient ends the authorization. The redirect URI must have been checked
func (o *oauthServer) redirectToClient(w http.ResponseWriter, r *http.Request, request authorizeRequest, issuer string, result url.Values) {
	if request.State != "" {
		result.Set("state", request.State)
	}
	result.Set("iss", issuer)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, request.RedirectURI+"?"+result.Encode(), http.StatusSeeOther)
}

// serveAuthorize shows the consent page and handles its answer. The user is signed in to ZorxAuth
func (o *oauthServer) serveAuthorize(w http.ResponseWriter, r *http.Request, userID string, username string) {
	settings := o.settings()
	if !settings.Enabled {
		serveErrorPage(w, http.StatusNotFound, "Signing in to the MCP endpoint is turned off.")
		return
	}
	if _, allowed := o.userAllowed(settings, userID); !allowed {
		o.log(fmt.Sprintf("User %q is not allowed to connect a client", username), nil)
		serveErrorPage(w, http.StatusForbidden, "The user "+username+" is not allowed to connect an AI client. "+
			"An administrator can add the MCP domain to the allowed hosts of this user in Connector.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		o.showConsent(w, r, settings, userID, username)
	case http.MethodPost:
		o.answerConsent(w, r, settings, userID, username)
	default:
		http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

func (o *oauthServer) showConsent(w http.ResponseWriter, r *http.Request, settings OAuthSettings, userID string, username string) {
	query := r.URL.Query()
	request := authorizeRequest{
		ClientID:    query.Get("client_id"),
		RedirectURI: query.Get("redirect_uri"),
		State:       query.Get("state"),
		Challenge:   query.Get("code_challenge"),
	}
	//Never redirect before these two are known to be right
	if !o.knownClient(request.ClientID) {
		serveErrorPage(w, http.StatusBadRequest, "The client ID is unknown. Leave it empty in the settings of Claude, or copy it from the MCP page of Connector.")
		return
	}
	if !validRedirect(request.ClientID, request.RedirectURI) {
		serveErrorPage(w, http.StatusBadRequest, "The redirect address is not allowed.")
		return
	}
	if len(request.State) > maxStateParamBytes {
		serveErrorPage(w, http.StatusBadRequest, "The request is too long.")
		return
	}

	fail := func(code string, description string) {
		o.redirectToClient(w, r, request, settings.PublicURL, url.Values{"error": {code}, "error_description": {description}})
	}
	if query.Get("response_type") != "code" {
		fail("unsupported_response_type", "only code is supported")
		return
	}
	challenge, err := base64.RawURLEncoding.DecodeString(request.Challenge)
	if query.Get("code_challenge_method") != "S256" || err != nil || len(challenge) != sha256.Size {
		fail("invalid_request", "PKCE with S256 is required")
		return
	}
	if !validResource(query["resource"], settings) {
		fail("invalid_target", "unknown resource")
		return
	}

	token := newSecret("")
	o.mutex.Lock()
	o.dropExpired()
	full := len(o.consents) >= maxPending
	if !full {
		o.consents[apitoken.Hash(token)] = pendingConsent{request, userID, o.now().Add(consentLifetime)}
	}
	o.mutex.Unlock()
	if full {
		serveErrorPage(w, http.StatusServiceUnavailable, "Too many open requests. Please try again later.")
		return
	}
	client := "Claude"
	if request.ClientID == claudeCodeClientID {
		client = "Claude Code"
	}
	servePage(w, http.StatusOK, consentPageData{
		Title:    "Connect " + client + " to Connector?",
		Client:   client,
		Local:    request.ClientID == claudeCodeClientID,
		Username: username,
		Resource: settings.PublicURL,
		Token:    token,
		Action:   r.URL.Path,

		RedirectURI: request.RedirectURI,

		Lifetimes: lifetimeOptions,
		IdleDays:  int(refreshTokenLifetime / (24 * time.Hour)),
	})
}

func (o *oauthServer) answerConsent(w http.ResponseWriter, r *http.Request, settings OAuthSettings, userID string, username string) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	//The form token proves that this user saw the consent page for exactly this request
	hash := apitoken.Hash(r.PostFormValue("consent"))
	o.mutex.Lock()
	consent, ok := o.consents[hash]
	if ok && consent.userID == userID {
		delete(o.consents, hash)
	}
	valid := ok && consent.userID == userID && o.now().Before(consent.expires)
	o.mutex.Unlock()
	if !valid {
		serveErrorPage(w, http.StatusBadRequest, "This page has expired. Please connect again from Claude.")
		return
	}

	if r.PostFormValue("decision") != "allow" {
		o.redirectToClient(w, r, consent.request, settings.PublicURL, url.Values{"error": {"access_denied"}})
		return
	}
	//Never fall back to a default, the user has to get what was chosen
	chosen := slices.IndexFunc(lifetimeOptions, func(option lifetimeOption) bool {
		return option.Value == r.PostFormValue("lifetime")
	})
	if chosen < 0 {
		serveErrorPage(w, http.StatusBadRequest, "The duration is not valid. Please connect again from Claude.")
		return
	}
	lifetime := lifetimeOptions[chosen]
	var ends time.Time
	if lifetime.Duration > 0 {
		ends = o.now().Add(lifetime.Duration)
	}
	code := newSecret("")
	o.mutex.Lock()
	o.dropExpired()
	full := len(o.codes) >= maxPending
	if !full {
		consent.expires = o.now().Add(codeLifetime)
		o.codes[apitoken.Hash(code)] = pendingCode{pendingConsent: consent, ends: ends}
	}
	o.mutex.Unlock()
	if full {
		o.redirectToClient(w, r, consent.request, settings.PublicURL, url.Values{"error": {"temporarily_unavailable"}})
		return
	}
	o.log(fmt.Sprintf("User %q allowed a client to connect, duration: %s", username, lifetime.Label), nil)
	o.redirectToClient(w, r, consent.request, settings.PublicURL, url.Values{"code": {code}})
}

// validResource checks the resource parameter (RFC 8707), which is optional
func validResource(resources []string, settings OAuthSettings) bool {
	for _, resource := range resources {
		resource = strings.TrimSuffix(resource, "/")
		if resource != settings.PublicURL+EndpointPath && resource != settings.PublicURL {
			return false
		}
	}
	return true
}

/*
	Token endpoint
*/

func (o *oauthServer) serveToken(w http.ResponseWriter, r *http.Request, settings OAuthSettings) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "invalid form")
		return
	}
	form := r.PostForm
	clientID := form.Get("client_id")
	if clientID == "" {
		//Some clients always use basic auth, here with an empty password
		if user, _, ok := r.BasicAuth(); ok {
			clientID, _ = url.QueryUnescape(user)
		}
	}
	if !o.knownClient(clientID) {
		oauthError(w, http.StatusUnauthorized, "invalid_client", "unknown client")
		return
	}
	if !validResource(form["resource"], settings) {
		oauthError(w, http.StatusBadRequest, "invalid_target", "unknown resource")
		return
	}

	var tokens tokenPair
	var err error
	switch form.Get("grant_type") {
	case "authorization_code":
		tokens, err = o.exchangeCode(settings, clientID, form.Get("code"), form.Get("redirect_uri"), form.Get("code_verifier"))
	case "refresh_token":
		tokens, err = o.refresh(settings, form.Get("refresh_token"))
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "only authorization_code and refresh_token are supported")
		return
	}
	if errors.Is(err, errInvalidGrant) {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "invalid, expired or revoked")
		return
	} else if err != nil {
		o.log("Unable to issue a token", err)
		oauthError(w, http.StatusInternalServerError, "server_error", "unable to issue a token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  tokens.access,
		"token_type":    "Bearer",
		"expires_in":    int(tokens.lifetime / time.Second),
		"refresh_token": tokens.refresh,
		"scope":         oauthScope,
	})
}

type tokenPair struct {
	access, refresh string
	lifetime        time.Duration //Of the access token
}

var errInvalidGrant = errors.New("invalid grant")

// userAllowed checks the user on every use, so removing a user has an effect at once
func (o *oauthServer) userAllowed(settings OAuthSettings, userID string) (string, bool) {
	if !settings.Enabled {
		return "", false
	}
	publicURL, err := url.Parse(settings.PublicURL)
	if err != nil || !o.sso.MayOpenHost(userID, publicURL.Hostname()) {
		return "", false
	}
	return o.sso.UsernameOf(userID)
}

func (o *oauthServer) exchangeCode(settings OAuthSettings, clientID string, code string, redirectURI string, verifier string) (tokenPair, error) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	hash := apitoken.Hash(code)
	pending, ok := o.codes[hash]
	if !ok || !o.now().Before(pending.expires) {
		return tokenPair{}, errInvalidGrant
	}
	if pending.grantID != "" {
		//Used twice, so the code was stolen. It is unknown who came first
		o.log("An authorization code was used twice, its connection is revoked", nil)
		o.removeGrant(pending.grantID)
		delete(o.codes, hash)
		return tokenPair{}, errInvalidGrant
	}
	challenge := sha256.Sum256([]byte(verifier))
	encoded := base64.RawURLEncoding.EncodeToString(challenge[:])
	if pending.request.ClientID != clientID || pending.request.RedirectURI != redirectURI ||
		subtle.ConstantTimeCompare([]byte(encoded), []byte(pending.request.Challenge)) != 1 {
		delete(o.codes, hash)
		return tokenPair{}, errInvalidGrant
	}
	if _, allowed := o.userAllowed(settings, pending.userID); !allowed {
		delete(o.codes, hash)
		return tokenPair{}, errInvalidGrant
	}

	o.dropExpired()
	if len(o.grants) >= maxGrants {
		return tokenPair{}, fmt.Errorf("more than %d connections, revoke some first", maxGrants)
	}
	now := o.now()
	g := &grant{ID: hash[:12], UserID: pending.userID, Created: now, LastUsed: now, Ends: pending.ends}
	o.grants[g.ID] = g
	pending.grantID = g.ID
	o.codes[hash] = pending
	tokens := o.issue(g)
	if err := o.saveLocked(); err != nil {
		delete(o.grants, g.ID)
		return tokenPair{}, err
	}
	return tokens, nil
}

func (o *oauthServer) refresh(settings OAuthSettings, secret string) (tokenPair, error) {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	hash := apitoken.Hash(secret)
	now := o.now()
	for _, g := range o.grants {
		for i := range g.Refresh {
			token := &g.Refresh[i]
			if token.Hash != hash {
				continue
			}
			if !now.Before(token.Expires) || g.ended(now) {
				return tokenPair{}, errInvalidGrant
			}
			if !token.Used.IsZero() && now.Sub(token.Used) > refreshReuseGrace {
				o.log(fmt.Sprintf("An old refresh token was used again, the connection %s is revoked", g.ID), nil)
				o.removeGrant(g.ID)
				return tokenPair{}, errInvalidGrant
			}
			if _, allowed := o.userAllowed(settings, g.UserID); !allowed {
				return tokenPair{}, errInvalidGrant
			}
			if token.Used.IsZero() {
				token.Used = now
			}
			g.LastUsed = now
			tokens := o.issue(g) //Moves the tokens, do not use token below
			if err := o.saveLocked(); err != nil {
				o.log("Unable to save the connections", err)
			}
			return tokens, nil
		}
	}
	return tokenPair{}, errInvalidGrant
}

// ended returns whether the duration chosen by the user is over
func (g *grant) ended(now time.Time) bool {
	return !g.Ends.IsZero() && !now.Before(g.Ends)
}

// issue adds a pair of tokens to a grant, which never outlive it. The mutex must be held
func (o *oauthServer) issue(g *grant) tokenPair {
	now := o.now()
	limit := func(lifetime time.Duration) time.Duration {
		if g.Ends.IsZero() {
			return lifetime
		}
		return min(lifetime, g.Ends.Sub(now))
	}
	add := func(tokens []issuedToken, secret string, lifetime time.Duration) []issuedToken {
		tokens = slices.DeleteFunc(tokens, func(token issuedToken) bool { return !now.Before(token.Expires) })
		if len(tokens) >= maxTokensPerGrant {
			tokens = slices.Delete(tokens, 0, len(tokens)-maxTokensPerGrant+1)
		}
		return append(tokens, issuedToken{Hash: apitoken.Hash(secret), Expires: now.Add(lifetime)})
	}
	tokens := tokenPair{newSecret(accessTokenPrefix), newSecret(refreshTokenPrefix), limit(accessTokenLifetime)}
	g.Access = add(g.Access, tokens.access, tokens.lifetime)
	g.Refresh = add(g.Refresh, tokens.refresh, limit(refreshTokenLifetime))
	return tokens
}

// verify returns the connection and user of an access token and whether the rate limit allows the request
func (o *oauthServer) verify(secret string) (id string, username string, allowed bool, err error) {
	settings := o.settings()
	if !settings.Enabled {
		return "", "", false, apitoken.ErrInvalid
	}
	//The prefix is not checked, tokens issued with an older one stay valid
	hash := apitoken.Hash(secret)
	now := o.now()
	o.mutex.Lock()
	defer o.mutex.Unlock()
	for _, g := range o.grants {
		if !slices.ContainsFunc(g.Access, func(token issuedToken) bool {
			return token.Hash == hash && now.Before(token.Expires)
		}) {
			continue
		}
		username, ok := o.userAllowed(settings, g.UserID)
		if !ok || g.ended(now) {
			return "", "", false, apitoken.ErrInvalid
		}
		limiter := o.limiters[g.UserID]
		if limiter == nil {
			limiter = rate.NewLimiter(requestsPerSecond, requestBurst)
			o.limiters[g.UserID] = limiter
		}
		if now.Sub(g.LastUsed) >= apitoken.LastUsedInterval {
			g.LastUsed = now
			o.saveLocked() //Only informative, the request does not depend on it
		}
		return g.ID, username, limiter.AllowN(now, 1), nil
	}
	return "", "", false, apitoken.ErrInvalid
}

/*
	Management
*/

// knownClient returns whether a client ID is the one of Claude or the one created here
func (o *oauthServer) knownClient(id string) bool {
	return id == claudeClientID || id == claudeCodeClientID || id == o.client()
}

// validRedirect checks the redirect URI of a known client. Claude Code listens on a random
// port of the machine of the user (RFC 8252), all others have to use claude.ai
func validRedirect(clientID string, redirectURI string) bool {
	if clientID != claudeCodeClientID {
		return redirectURI == oauthRedirectURI
	}
	parsed, err := url.Parse(redirectURI)
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	if host != "localhost" && host != "127.0.0.1" {
		return false
	}
	if port := parsed.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
		host += ":" + port
	}
	return redirectURI == "http://"+host+"/callback" //Nothing else may be in it
}

func (o *oauthServer) client() string {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	return o.clientID
}

// expires returns when the last refresh token expires
func (g *grant) expires() time.Time {
	var last time.Time
	for _, token := range g.Refresh {
		if token.Expires.After(last) {
			last = token.Expires
		}
	}
	return last
}

// dropExpired cleans up. The mutex must be held
func (o *oauthServer) dropExpired() {
	now := o.now()
	for hash, consent := range o.consents {
		if !now.Before(consent.expires) {
			delete(o.consents, hash)
		}
	}
	for hash, code := range o.codes {
		if !now.Before(code.expires) {
			delete(o.codes, hash)
		}
	}
	for id, g := range o.grants {
		if !now.Before(g.expires()) || g.ended(now) {
			delete(o.grants, id)
		}
	}
}

func (o *oauthServer) saveLocked() error {
	grants := make([]*grant, 0, len(o.grants))
	for _, g := range o.grants {
		grants = append(grants, g)
	}
	return o.save(grants)
}

// removeGrant revokes a connection. The mutex must be held
func (o *oauthServer) removeGrant(id string) error {
	if _, ok := o.grants[id]; !ok {
		return errors.New("connection not found")
	}
	delete(o.grants, id)
	if err := o.saveLocked(); err != nil {
		o.log("Unable to save the connections", err)
		return fmt.Errorf("revoked until the next restart only, saving failed: %w", err)
	}
	return nil
}

func (o *oauthServer) list() []GrantInfo {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	o.dropExpired()
	infos := []GrantInfo{}
	for _, g := range o.grants {
		username, ok := o.sso.UsernameOf(g.UserID)
		if !ok {
			username = "(deleted user)"
		}
		info := GrantInfo{ID: g.ID, Username: username, Created: g.Created.Unix(), LastUsed: g.LastUsed.Unix(), Expires: g.expires().Unix()}
		if !g.Ends.IsZero() {
			info.Ends = g.Ends.Unix()
		}
		infos = append(infos, info)
	}
	sort.Slice(infos, func(i, j int) bool {
		if infos[i].Created != infos[j].Created {
			return infos[i].Created < infos[j].Created
		}
		return infos[i].ID < infos[j].ID
	})
	return infos
}
