package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sofyan48/connector/mod/domainapi"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/redirection"
	"github.com/sofyan48/connector/mod/info/logger"
)

func TestDomainBackendRedirects(t *testing.T) {
	oldTable, oldRouter := redirectTable, dynamicProxyRouter
	defer func() { redirectTable, dynamicProxyRouter = oldTable, oldRouter }()
	folder := t.TempDir()
	open := func() {
		var err error
		if redirectTable, err = redirection.NewRuleTable(folder, false, false, nil); err != nil {
			t.Fatal(err)
		}
	}
	open()
	dynamicProxyRouter = &dynamicproxy.Router{ProxyEndpoints: &dynamicproxy.EndpointTable{}}
	for domain, tags := range map[string][]string{"*.example.com": nil, "*": nil, "customer.com": {domainAPITag}} {
		dynamicProxyRouter.ProxyEndpoints.Store(domain, &dynamicproxy.ProxyEndpoint{RootOrMatchingDomain: domain, Tags: tags})
	}
	redirectTable.AddRedirectRule("admin.com", "https://a.com", true, 307, false, "all")
	redirectTable.AddRedirectRule("Blog.com/old", "https://a.com", true, 307, false, "all")
	redirectTable.AddRedirectRule(`.*\.regex\.com`, "https://a.com", false, 307, false, "all")

	backend := domainBackend{}
	set := func(domain string) error {
		return backend.SetRedirect(domainapi.Redirect{Domain: domain, Target: "https://new.com", StatusCode: 301, KeepPath: true, Enabled: true})
	}
	for _, domain := range []string{"tenant.example.com", "admin.com", "blog.com"} {
		if err := set(domain); !errors.Is(err, domainapi.ErrConflict) {
			t.Errorf("%s: %v", domain, err)
		}
	}
	for _, domain := range []string{"customer.com", "old.com", "old.com"} {
		if err := set(domain); err != nil {
			t.Errorf("%s: %v", domain, err)
		}
	}

	location := func(address string) string {
		r := httptest.NewRequest("GET", address, nil)
		if !redirectTable.IsRedirectable(r) {
			return ""
		}
		w := httptest.NewRecorder()
		redirectTable.HandleRedirect(w, r)
		return w.Header().Get("Location")
	}
	open() //Kept after a restart
	for _, regex := range []bool{false, true} {
		redirectTable.AllowRegex = regex
		for address, want := range map[string]string{
			"http://old.com/a?b=1":      "https://new.com/a?b=1",
			"http://old.com.au/":        "",
			"http://veryold.com/":       "",
			"http://other.com/old.com/": "",
			"http://sub.old.com/":       "",
			"http://admin.com/":         "https://a.com/",
			"http://customer.com/":      "https://new.com/",
		} {
			if got := location(address); got != want {
				t.Errorf("regex %v, %s: got %q", regex, address, got)
			}
		}
	}
	if err := set("a.regex.com"); !errors.Is(err, domainapi.ErrConflict) {
		t.Errorf("used by a regular expression: %v", err)
	}
	redirectTable.AllowRegex = false

	//Rules of the administrator are neither listed nor removed
	if list := backend.Redirects(); len(list) != 2 {
		t.Errorf("listed %+v", list)
	}
	redirectTable.AddRedirectRule("mine.com/", "https://a.com", true, 307, false, "all")
	backend.RemoveRedirect("mine.com")
	if location("http://mine.com/") == "" {
		t.Error("removed a rule of the administrator")
	}
	if err := backend.RemoveRedirect("old.com"); err != nil || location("http://old.com/") != "" {
		t.Errorf("not removed: %v", err)
	}
}

func TestRedirectNeedsDestination(t *testing.T) {
	oldTable := redirectTable
	defer func() { redirectTable = oldTable }()
	var err error
	if redirectTable, err = redirection.NewRuleTable(t.TempDir(), false, false, nil); err != nil {
		t.Fatal(err)
	}
	redirectTable.AddRedirectRule("a.com", "https://b.com", true, 307, false, "all")
	form := url.Values{"redirectUrl": {"new.com"}, "originalRedirectUrl": {"a.com"}, "newRedirectUrl": {"a.com"}}
	for name, handler := range map[string]http.HandlerFunc{"add": handleAddRedirectionRule, "edit": handleEditRedirectionRule} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler(w, r)
		if !strings.Contains(w.Body.String(), "destination") || strings.Contains(w.Body.String(), "OK") {
			t.Errorf("%s: %s", name, w.Body)
		}
	}
	rules := redirectTable.GetAllRedirectRules()
	if len(rules) != 1 || rules[0].TargetURL != "https://b.com" {
		t.Errorf("rules changed: %d", len(rules))
	}
}

func TestDomainBackendUpstreamSettings(t *testing.T) {
	oldRouter, oldBalancer, oldFolder := dynamicProxyRouter, loadBalancer, CONF_HTTP_PROXY
	defer func() { dynamicProxyRouter, loadBalancer, CONF_HTTP_PROXY = oldRouter, oldBalancer, oldFolder }()
	CONF_HTTP_PROXY = t.TempDir()
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{SystemUUID: "test", Logger: log})
	defer loadBalancer.Close()
	if dynamicProxyRouter, err = dynamicproxy.NewDynamicProxy(dynamicproxy.RouterOption{LoadBalancer: loadBalancer}); err != nil {
		t.Fatal(err)
	}

	backend := domainBackend{}
	set := func(upstream string) *loadbalance.Upstream {
		t.Helper()
		if err := backend.SetHost("customer.com", upstream); err != nil {
			t.Fatal(err)
		}
		origins := backend.host("customer.com").ActiveOrigins
		if len(origins) != 1 {
			t.Fatalf("%d upstreams", len(origins))
		}
		if got, _ := backend.Upstream("customer.com"); got != upstream {
			t.Errorf("got %s, want %s", got, upstream)
		}
		return origins[0]
	}

	origin := set("http://10.0.0.1:80")
	if !origin.SkipWebSocketOriginCheck || origin.SkipCertValidations || origin.Weight != 1 {
		t.Errorf("new host: %+v", origin)
	}

	//What the administrator changed is kept when the address changes
	origin.SkipCertValidations = true
	origin.SkipWebSocketOriginCheck = false
	origin.RespTimeout = 5000
	origin.MaxConn = 7
	origin.DisableKeepAlive = true
	changed := set("https://10.0.0.2:443")
	if !changed.SkipCertValidations || changed.SkipWebSocketOriginCheck || changed.RespTimeout != 5000 || changed.MaxConn != 7 || !changed.DisableKeepAlive {
		t.Errorf("settings are lost: %+v", changed)
	}
	if origin.OriginIpOrDomain != "10.0.0.1:80" {
		t.Error("changed the upstream that is still in use")
	}

	//A host without an active upstream gets the defaults
	backend.host("customer.com").ActiveOrigins = nil
	if origin := set("http://10.0.0.3:80"); !origin.SkipWebSocketOriginCheck || origin.SkipCertValidations {
		t.Errorf("without an upstream: %+v", origin)
	}
}
