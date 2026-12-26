package domainapi

/*
	redirects.go

	Redirects of whole domains. They are stored by the backend only. A redirect does
	not obtain a certificate, that is done by adding the same name as a domain.
*/

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"

	"golang.org/x/net/idna"
)

const (
	redirectsPath = PathPrefix + "redirects"

	maxRedirects    = 1000 //Every request to the proxy is compared with all of them
	maxTargetLength = 2048
)

var (
	errRedirectNotFound = errors.New("redirect not found")
	errRedirectLimit    = fmt.Errorf("at most %d redirects are allowed", maxRedirects)
)

// Redirect sends all visitors of a domain to another address
type Redirect struct {
	Domain     string `json:"domain"`
	Target     string `json:"target"`
	StatusCode int    `json:"status_code"`
	KeepPath   bool   `json:"keep_path"` //Append the path and query of the request to the target
	Enabled    bool   `json:"enabled"`   //Can only be changed by the administrator
}

// normalizeTarget returns the absolute URL that visitors of the domain are sent to
func normalizeTarget(domain string, target string, keepPath bool) (string, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", inputErrorf("target is missing")
	}
	if len(target) > maxTargetLength {
		return "", inputErrorf("target is too long")
	}
	parsed, err := url.Parse(target)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", inputErrorf("invalid target, use the form https://www.example.com/path")
	}
	if keepPath && (parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(target, "#")) {
		return "", inputErrorf("a target with a query or fragment needs keep_path set to false")
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if ascii, err := idna.Lookup.ToASCII(host); err == nil {
		host = ascii
	}
	if host == domain {
		return "", inputErrorf("the target must be on another domain")
	}
	return parsed.String(), nil
}

// SetRedirect creates or replaces the redirect of a domain
func (m *Manager) SetRedirect(redirect Redirect) (view Redirect, created bool, err error) {
	if redirect.Domain, err = normalizeDomain(redirect.Domain); err != nil {
		return Redirect{}, false, err
	}
	if redirect.Target, err = normalizeTarget(redirect.Domain, redirect.Target, redirect.KeepPath); err != nil {
		return Redirect{}, false, err
	}
	if redirect.StatusCode != http.StatusMovedPermanently && redirect.StatusCode != http.StatusTemporaryRedirect {
		return Redirect{}, false, inputErrorf("status_code must be 301 or 307")
	}
	if slices.Contains(m.Settings().Targets, redirect.Domain) {
		return Redirect{}, false, ErrConflict
	}

	m.hostMutex.Lock()
	defer m.hostMutex.Unlock()
	redirects := m.options.Backend.Redirects()
	index := slices.IndexFunc(redirects, func(r Redirect) bool { return r.Domain == redirect.Domain })
	redirect.Enabled = true
	if index >= 0 {
		redirect.Enabled = redirects[index].Enabled
	} else if len(redirects) >= maxRedirects {
		return Redirect{}, false, errRedirectLimit
	}
	if err := m.options.Backend.SetRedirect(redirect); err != nil {
		return Redirect{}, false, err
	}
	return redirect, index < 0, nil
}

// RemoveRedirect deletes the redirect of a domain
func (m *Manager) RemoveRedirect(domain string) error {
	m.hostMutex.Lock()
	defer m.hostMutex.Unlock()
	redirect, err := m.GetRedirect(domain)
	if err != nil {
		return err
	}
	return m.options.Backend.RemoveRedirect(redirect.Domain)
}

// GetRedirect returns the redirect of a domain
func (m *Manager) GetRedirect(domain string) (Redirect, error) {
	domain, err := normalizeDomain(domain)
	if err != nil {
		return Redirect{}, err
	}
	for _, redirect := range m.options.Backend.Redirects() {
		if redirect.Domain == domain {
			return redirect, nil
		}
	}
	return Redirect{}, errRedirectNotFound
}

// ListRedirects returns all redirects sorted by domain
func (m *Manager) ListRedirects() []Redirect {
	list := append([]Redirect{}, m.options.Backend.Redirects()...)
	sort.Slice(list, func(i, j int) bool { return list[i].Domain < list[j].Domain })
	return list
}

func (m *Manager) registerRedirects(mux *http.ServeMux) {
	handle := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !m.Settings().Redirects {
				sendError(w, http.StatusForbidden, "redirects_disabled", "redirects are not allowed in the settings of the API")
				return
			}
			handler(w, r)
		})
	}
	handle("GET "+redirectsPath, func(w http.ResponseWriter, r *http.Request) {
		sendJSON(w, http.StatusOK, map[string]any{"redirects": m.ListRedirects()})
	})
	handle("GET "+redirectsPath+"/{domain}", func(w http.ResponseWriter, r *http.Request) {
		redirect, err := m.GetRedirect(r.PathValue("domain"))
		if err != nil {
			m.sendDomainError(w, err)
			return
		}
		sendJSON(w, http.StatusOK, redirect)
	})
	handle("PUT "+redirectsPath+"/{domain}", m.handlePutRedirect)
	handle("DELETE "+redirectsPath+"/{domain}", func(w http.ResponseWriter, r *http.Request) {
		if err := m.RemoveRedirect(r.PathValue("domain")); err != nil {
			m.sendDomainError(w, err)
			return
		}
		m.logChange(r, "removed", "redirect")
		w.WriteHeader(http.StatusNoContent)
	})
}

func (m *Manager) handlePutRedirect(w http.ResponseWriter, r *http.Request) {
	request := struct {
		Target     string `json:"target"`
		StatusCode int    `json:"status_code"`
		KeepPath   bool   `json:"keep_path"`
	}{StatusCode: http.StatusTemporaryRedirect, KeepPath: true}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		sendError(w, http.StatusBadRequest, "invalid_request", `the body must be {"target": "https://...", "status_code": 307, "keep_path": true}, only target is required`)
		return
	}
	redirect, created, err := m.SetRedirect(Redirect{
		Domain:     r.PathValue("domain"),
		Target:     request.Target,
		StatusCode: request.StatusCode,
		KeepPath:   request.KeepPath,
	})
	if err != nil {
		m.sendDomainError(w, err)
		return
	}
	if created {
		m.logChange(r, "created", "redirect")
		sendJSON(w, http.StatusCreated, redirect)
		return
	}
	m.logChange(r, "updated", "redirect")
	sendJSON(w, http.StatusOK, redirect)
}
