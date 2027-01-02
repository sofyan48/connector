package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sofyan48/connector/mod/access"
	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/database/dbinc"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/captcha"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
	"github.com/sofyan48/connector/mod/info/logger"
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

// The form of a new host can turn it on, so the host is never open without it
func TestAddHostWithThreatDetection(t *testing.T) {
	oldRouter, oldBalancer, oldAccess, oldFolder := dynamicProxyRouter, loadBalancer, accessController, CONF_HTTP_PROXY
	defer func() {
		dynamicProxyRouter, loadBalancer, accessController, CONF_HTTP_PROXY = oldRouter, oldBalancer, oldAccess, oldFolder
	}()
	CONF_HTTP_PROXY = t.TempDir()
	accessController = &access.Controller{DefaultAccessRule: &access.AccessRule{ID: "default"}, ProxyAccessRule: &sync.Map{}}
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{SystemUUID: "test", Logger: log})
	defer loadBalancer.Close()
	if dynamicProxyRouter, err = dynamicproxy.NewDynamicProxy(dynamicproxy.RouterOption{LoadBalancer: loadBalancer}); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct {
		sent, mode, sentBan string
		ban                 bool
	}{
		"on.example.com":      {"true", threatdetect.ModePreview, "false", false},
		"ban.example.com":     {"true", threatdetect.ModePreview, "true", true},
		"off.example.com":     {"false", threatdetect.ModeOff, "true", false},
		"missing.example.com": {"", threatdetect.ModeOff, "", false},
	} {
		form := url.Values{"type": {"host"}, "rootname": {name}, "ep": {"10.0.0.1:80"}, "detectThreats": {c.sent}, "banAttackers": {c.sentBan}}
		request := httptest.NewRequest(http.MethodPost, "/api/proxy/add", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		ReverseProxyHandleAddEndpoint(response, request)
		running, err := dynamicProxyRouter.LoadProxy(name)
		if err != nil {
			t.Fatalf("%s: %v, %s", name, err, response.Body)
		}
		//The file is what is loaded after a restart
		content, err := os.ReadFile(filepath.Join(CONF_HTTP_PROXY, name+".config"))
		if err != nil {
			t.Fatal(err)
		}
		saved := &dynamicproxy.ProxyEndpoint{}
		if err := json.Unmarshal(content, saved); err != nil {
			t.Fatal(err)
		}
		if running.ThreatDetection.Mode != c.mode || saved.ThreatDetection.Mode != c.mode {
			t.Errorf("%s: running %q, saved %q, want %q", name, running.ThreatDetection.Mode, saved.ThreatDetection.Mode, c.mode)
		}
		if running.ThreatDetection.BanAttackers != c.ban || saved.ThreatDetection.BanAttackers != c.ban {
			t.Errorf("%s: ban running %v, saved %v, want %v", name, running.ThreatDetection.BanAttackers, saved.ThreatDetection.BanAttackers, c.ban)
		}
	}
}

// Both are on in a new installation, so the panel must not show them as off
func TestPort80SettingsDefaultToOn(t *testing.T) {
	oldRouter, oldDatabase := dynamicProxyRouter, sysdb
	defer func() { dynamicProxyRouter, sysdb = oldRouter, oldDatabase }()
	dynamicProxyRouter = &dynamicproxy.Router{Option: &dynamicproxy.RouterOption{}}

	for _, backend := range []dbinc.BackendType{dbinc.BackendLevelDB, dbinc.BackendBoltDB} {
		db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"), backend)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		sysdb = db
		sysdb.NewTable("settings")

		check := func(state string, port80 string, redirect string) {
			t.Helper()
			for _, c := range []struct {
				handler http.HandlerFunc
				want    string
			}{{HandleUpdatePort80Listener, port80}, {HandleUpdateHttpsRedirect, redirect}} {
				w := httptest.NewRecorder()
				c.handler(w, httptest.NewRequest(http.MethodGet, "/", nil))
				if got := strings.TrimSpace(w.Body.String()); got != c.want {
					t.Errorf("%s, %s: got %s, want %s", backend, state, got, c.want)
				}
			}
		}
		check("new installation", `{"config":true,"runtime":false}`, "true")
		sysdb.Write("settings", "listenP80", false)
		sysdb.Write("settings", "redirect", false)
		check("turned off", `{"config":false,"runtime":false}`, "false")
		sysdb.Write("settings", "listenP80", true)
		sysdb.Write("settings", "redirect", true)
		check("turned on", `{"config":true,"runtime":false}`, "true")
	}
}

// The panel cannot send the CAPTCHA exception rules, so saving a host must not delete them
func TestEditHostKeepsCaptchaExceptions(t *testing.T) {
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
	if err := (domainBackend{}).SetHost("example.com", "http://10.0.0.1:80"); err != nil {
		t.Fatal(err)
	}
	running := func() *dynamicproxy.ProxyEndpoint {
		t.Helper()
		host, err := dynamicProxyRouter.LoadProxy("example.com")
		if err != nil {
			t.Fatal(err)
		}
		return host
	}

	edit := func(form url.Values) *dynamicproxy.ProxyEndpoint {
		t.Helper()
		form.Set("rootname", "example.com")
		request := httptest.NewRequest(http.MethodPost, "/api/proxy/edit", strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		ReverseProxyHandleEditEndpoint(response, request)
		if strings.Contains(response.Body.String(), "error") {
			t.Fatal(response.Body)
		}
		//The file is what is loaded after a restart
		saved, err := os.ReadFile(filepath.Join(CONF_HTTP_PROXY, "example.com.config"))
		if err != nil {
			t.Fatal(err)
		}
		host := &dynamicproxy.ProxyEndpoint{}
		if err := json.Unmarshal(saved, host); err != nil {
			t.Fatal(err)
		}
		return host
	}
	captchaOn := func(siteKey string) url.Values {
		return url.Values{"captcha": {"true"}, "captchaSiteKey": {siteKey}, "captchaSecretKey": {"secret"}}
	}

	//A host without rules gets none
	if host := edit(captchaOn("first")); !host.RequireCaptcha || len(host.CaptchaConfig.ExceptionRules) != 0 {
		t.Fatalf("new settings: %+v", host.CaptchaConfig)
	}
	if host := edit(url.Values{}); host.RequireCaptcha || host.CaptchaConfig != nil {
		t.Errorf("turned off without rules: %+v", host.CaptchaConfig)
	}
	edit(captchaOn("first"))
	running().CaptchaConfig.ExceptionRules = []*captcha.ExceptionRule{
		{RuleType: captcha.ExceptionTypePaths, PathPrefix: "/health"},
		{RuleType: captcha.ExceptionTypeCIDR, CIDR: "10.0.0.0/8"},
	}

	check := func(step string, host *dynamicproxy.ProxyEndpoint, on bool, siteKey string) {
		t.Helper()
		for place, host := range map[string]*dynamicproxy.ProxyEndpoint{"file": host, "runtime": running()} {
			if host.RequireCaptcha != on || host.CaptchaConfig == nil {
				t.Errorf("%s, %s: CAPTCHA %v, settings %+v", step, place, host.RequireCaptcha, host.CaptchaConfig)
				continue
			}
			if host.CaptchaConfig.SiteKey != siteKey {
				t.Errorf("%s, %s: site key %q, want %q", step, place, host.CaptchaConfig.SiteKey, siteKey)
			}
			rules := host.CaptchaConfig.ExceptionRules
			if len(rules) != 2 || rules[0].PathPrefix != "/health" || rules[1].CIDR != "10.0.0.0/8" {
				t.Errorf("%s, %s: lost the exception rules, %d left", step, place, len(rules))
			}
		}
	}
	check("edit", edit(captchaOn("second")), true, "second")
	check("turn off", edit(url.Values{}), false, "")
	check("turn on again", edit(captchaOn("third")), true, "third")
}

// Clients that do not know the setting must not reset it, and a typo must not be saved
func TestEditHostLoadBalanceAlgorithm(t *testing.T) {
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
	if err := (domainBackend{}).SetHost("example.com", "http://10.0.0.1:80"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		form   url.Values
		want   string
		failed bool
	}{
		{url.Values{}, "", false},
		{url.Values{"lbAlgorithm": {"round-robin"}}, "round-robin", false},
		{url.Values{}, "round-robin", false},
		{url.Values{"lbAlgorithm": {"fastest"}}, "round-robin", true},
		{url.Values{"lbAlgorithm": {"least-connections"}}, "least-connections", false},
		{url.Values{"lbAlgorithm": {"random"}}, "random", false},
	} {
		step.form.Set("rootname", "example.com")
		request := httptest.NewRequest(http.MethodPost, "/api/proxy/edit", strings.NewReader(step.form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		ReverseProxyHandleEditEndpoint(response, request)
		if failed := strings.Contains(response.Body.String(), "error"); failed != step.failed {
			t.Errorf("%v: got %s", step.form, response.Body)
		}
		running, err := dynamicProxyRouter.LoadProxy("example.com")
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filepath.Join(CONF_HTTP_PROXY, "example.com.config"))
		if err != nil {
			t.Fatal(err)
		}
		saved := &dynamicproxy.ProxyEndpoint{}
		if err := json.Unmarshal(content, saved); err != nil {
			t.Fatal(err)
		}
		if running.LoadBalanceAlgorithm != step.want || step.want != "" && saved.LoadBalanceAlgorithm != step.want {
			t.Errorf("%v: running %q, saved %q, want %q", step.form, running.LoadBalanceAlgorithm, saved.LoadBalanceAlgorithm, step.want)
		}
	}
}
