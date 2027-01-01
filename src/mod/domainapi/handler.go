package domainapi

/*
	handler.go

	The HTTP interface for other programs. It must not be behind the CSRF protection
	of the management interface, every request needs a token.

	GET    /api/v1/domains
	GET    /api/v1/domains/{domain}
	PUT    /api/v1/domains/{domain}   body: {"upstream": "http://10.0.0.5:3000"}, optional for existing domains
	DELETE /api/v1/domains/{domain}

	GET    /api/v1/redirects
	GET    /api/v1/redirects/{domain}
	PUT    /api/v1/redirects/{domain} body: {"target": "https://www.example.com"}
	DELETE /api/v1/redirects/{domain}
*/

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/sofyan48/connector/mod/apitoken"
	"golang.org/x/time/rate"
)

const (
	PathPrefix     = "/api/v1/"
	domainsPath    = PathPrefix + "domains"
	maxRequestBody = 4 * 1024
)

// Handler returns the API for the paths below PathPrefix
func (m *Manager) Handler() http.Handler {
	return m.handler
}

func (m *Manager) newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+domainsPath, func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, http.StatusOK, map[string]any{"domains": m.List()})
	})
	mux.HandleFunc("GET "+domainsPath+"/{domain}", func(w http.ResponseWriter, r *http.Request) {
		domain, err := m.Get(r.PathValue("domain"))
		if err != nil {
			m.sendDomainError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, domain)
	})
	mux.HandleFunc("PUT "+domainsPath+"/{domain}", m.handlePut)
	mux.HandleFunc("DELETE "+domainsPath+"/{domain}", func(w http.ResponseWriter, r *http.Request) {
		if err := m.Remove(r.PathValue("domain")); err != nil {
			m.sendDomainError(w, err)
			return
		}
		m.logChange(r, "removed", "domain")
		w.WriteHeader(http.StatusNoContent)
	})
	m.registerRedirects(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		for _, path := range []string{domainsPath, redirectsPath} {
			if r.URL.Path == path || strings.HasPrefix(r.URL.Path, path+"/") {
				sendError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
				return
			}
		}
		sendError(w, http.StatusNotFound, "not_found", "unknown path")
	})
	return m.requireToken(mux)
}

func (m *Manager) requireToken(next http.Handler) http.Handler {
	rejectedLog := rate.NewLimiter(rate.Every(10*time.Second), 5) //Keeps attackers from flooding the log
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !m.Settings().Enabled {
			sendError(w, http.StatusNotFound, "disabled", "the API is disabled")
			return
		}
		scheme, secret, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") {
			secret = ""
		}
		token, allowed, err := m.tokens.Verify(strings.TrimSpace(secret))
		if err != nil {
			if rejectedLog.Allow() {
				host, _, _ := net.SplitHostPort(r.RemoteAddr)
				m.log("Request from "+host+" rejected: missing or invalid token", nil)
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			sendError(w, http.StatusUnauthorized, "unauthorized", "missing, invalid or expired token")
			return
		}
		if !allowed {
			w.Header().Set("Retry-After", "5")
			sendError(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
			return
		}
		next.ServeHTTP(w, r.WithContext(withToken(r.Context(), token)))
	})
}

func (m *Manager) handlePut(w http.ResponseWriter, r *http.Request) {
	request := struct {
		Upstream string `json:"upstream"`
	}{}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	//The body is optional for existing domains
	if err := decoder.Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		sendError(w, http.StatusBadRequest, "invalid_request", `the body must be {"upstream": "..."}`)
		return
	}
	domain, created, err := m.Set(r.PathValue("domain"), request.Upstream)
	if err != nil {
		m.sendDomainError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		m.logChange(r, "created", "domain")
	} else if request.Upstream != "" {
		m.logChange(r, "updated", "domain")
	}
	sendJSON(w, status, domain)
}

func (m *Manager) logChange(r *http.Request, action string, object string) {
	token, _ := r.Context().Value(tokenKey{}).(apitoken.Token)
	m.log(fmt.Sprintf("Token %q (%s) %s the %s %q", token.Name, token.ID, action, object, r.PathValue("domain")), nil)
}

func (m *Manager) sendDomainError(w http.ResponseWriter, err error) {
	var input inputError
	switch {
	case errors.As(err, &input):
		sendError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrNotFound), errors.Is(err, errRedirectNotFound):
		sendError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrConflict):
		sendError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, errLimit), errors.Is(err, errRedirectLimit):
		sendError(w, http.StatusForbidden, "limit_reached", err.Error())
	default:
		m.log("Request failed", err)
		sendError(w, http.StatusInternalServerError, "internal_error", "see the system log of Connector")
	}
}

func sendJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func sendError(w http.ResponseWriter, status int, code string, message string) {
	sendJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

type tokenKey struct{}

func withToken(ctx context.Context, token apitoken.Token) context.Context {
	return context.WithValue(ctx, tokenKey{}, token)
}
