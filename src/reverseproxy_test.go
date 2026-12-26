package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/sofyan48/connector/mod/access"
	"github.com/sofyan48/connector/mod/dynamicproxy"
)

func TestHostWithName(t *testing.T) {
	oldRouter := dynamicProxyRouter
	defer func() { dynamicProxyRouter = oldRouter }()
	dynamicProxyRouter = &dynamicproxy.Router{ProxyEndpoints: &dynamicproxy.EndpointTable{}}
	dynamicProxyRouter.ProxyEndpoints.Store("example.com", &dynamicproxy.ProxyEndpoint{RootOrMatchingDomain: "Example.com", MatchingDomainAlias: []string{"www.example.com"}})
	dynamicProxyRouter.ProxyEndpoints.Store("*.wild.com", &dynamicproxy.ProxyEndpoint{RootOrMatchingDomain: "*.wild.com"})

	for name, want := range map[string]string{
		"example.com":       "Example.com",
		" EXAMPLE.com ":     "Example.com",
		"WWW.example.com":   "Example.com",
		"other.example.com": "",
		"*.wild.com":        "*.wild.com",
		"app.wild.com":      "",
	} {
		if got := hostWithName(name); got != want {
			t.Errorf("%q: got %q, want %q", name, got, want)
		}
	}
}

func TestAddHostKeepsExisting(t *testing.T) {
	oldRouter, oldAccess := dynamicProxyRouter, accessController
	defer func() { dynamicProxyRouter, accessController = oldRouter, oldAccess }()
	accessController = &access.Controller{DefaultAccessRule: &access.AccessRule{ID: "default"}, ProxyAccessRule: &sync.Map{}}
	existing := &dynamicproxy.ProxyEndpoint{RootOrMatchingDomain: "example.com", MatchingDomainAlias: []string{"www.example.com"}}
	dynamicProxyRouter = &dynamicproxy.Router{ProxyEndpoints: &dynamicproxy.EndpointTable{}}
	dynamicProxyRouter.ProxyEndpoints.Store("example.com", existing)

	for _, names := range []string{"example.com", "Example.com", "www.example.com", "new.com, www.example.com"} {
		form := url.Values{"type": {"host"}, "rootname": {names}, "ep": {"10.0.0.1:80"}}
		request := httptest.NewRequest(http.MethodPost, "/api/proxy/add", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		ReverseProxyHandleAddEndpoint(response, request)
		if !strings.Contains(response.Body.String(), "already used by the host example.com") {
			t.Errorf("%s: %s", names, response.Body)
		}
		hosts := 0
		dynamicProxyRouter.ProxyEndpoints.Range(func(_, value any) bool {
			hosts++
			if value != existing {
				t.Errorf("%s: the host was replaced", names)
			}
			return true
		})
		if hosts != 1 {
			t.Errorf("%s: %d hosts", names, hosts)
		}
	}
}
