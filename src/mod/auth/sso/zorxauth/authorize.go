package zorxauth

/*
	authorize.go

	Lets another module ask the user who is signed in to the gateway to authorize
	something, e.g. the OAuth consent page of the MCP endpoint
*/

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// AuthorizePath is the path of the consent page on the gateway
const AuthorizePath = "/oauth/authorize"

// AuthorizeHandler is called for signed in users only. It has to check if the user may authorize anything
type AuthorizeHandler func(w http.ResponseWriter, r *http.Request, userID string, username string)

// SetAuthorizeHandler sets what serves AuthorizePath, nothing by default
func (ar *AuthRouter) SetAuthorizeHandler(handler AuthorizeHandler) {
	ar.authorizeHandler.Store(&handler)
}

// AuthorizeURL returns the public URL of AuthorizePath
func (ar *AuthRouter) AuthorizeURL() (string, error) {
	if !ar.Options.EnableAuthGateway {
		return "", errors.New("the ZorxAuth gateway is disabled")
	}
	base, err := ensureAbsoluteHTTPURL(ar.Options.SSORedirectURL, "https")
	if err != nil {
		return "", errors.New("the SSO redirect URL of ZorxAuth is not set")
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	return parsed.Scheme + "://" + parsed.Host + AuthorizePath, nil
}

// UsernameOf returns the current name of a user, and false if the user no longer exists
func (ar *AuthRouter) UsernameOf(userID string) (string, bool) {
	if userID == "" {
		return "", false
	}
	user, err := ar.getUserByID(userID)
	if err != nil {
		return "", false
	}
	return user.Username, true
}

// MayOpenHost returns whether the allowed hosts of a user, or of the group policy, include a host
func (ar *AuthRouter) MayOpenHost(userID string, host string) bool {
	user, err := ar.getUserByID(userID)
	return err == nil && ar.ValidateUserAccessToHost(user.Username, host)
}

// gatewayTarget returns where on the gateway itself to go after a login with this
// redirect parameter, or an empty string if it is the URL of a protected host
func gatewayTarget(redirect string) string {
	if redirect == "/" {
		return "/user"
	}
	if strings.HasPrefix(redirect, AuthorizePath+"?") {
		return redirect
	}
	return ""
}

func (gs *GatewayServer) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	if gs.ServeGatewayDisabled(w, r) {
		return
	}
	handler := gs.router.authorizeHandler.Load()
	if handler == nil {
		http.NotFound(w, r)
		return
	}
	user := gs.router.getSSOSessionUser(r)
	if user == nil {
		if r.Method != http.MethodGet {
			http.Error(w, "Not signed in", http.StatusUnauthorized)
			return
		}
		target := AuthorizePath + "?" + r.URL.RawQuery
		http.Redirect(w, r, "/?redirect="+url.QueryEscape(target), http.StatusSeeOther)
		return
	}
	(*handler)(w, r, user.ID, user.Username)
}
