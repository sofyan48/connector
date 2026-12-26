package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
)

func TestMCPToolSchemas(t *testing.T) {
	registerMCPTools(mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)) //Panics if a schema is invalid
}

func TestMCPHostHidesSecrets(t *testing.T) {
	js, err := json.Marshal(mcpDescribeHost(&dynamicproxy.ProxyEndpoint{
		RootOrMatchingDomain: "example.com",
		ActiveOrigins:        []*loadbalance.Upstream{{OriginIpOrDomain: "user:SECRET@10.0.0.1:80/app?key=SECRET"}},
		CaptchaConfig:        &dynamicproxy.CaptchaConfig{SecretKey: "SECRET"},
		AuthenticationProvider: &dynamicproxy.AuthenticationProvider{
			AuthMethod:           dynamicproxy.AuthMethodBasic,
			BasicAuthCredentials: []*dynamicproxy.BasicAuthCredentials{{Username: "SECRET", PasswordHash: "SECRET"}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(js), "SECRET") || !strings.Contains(string(js), `"10.0.0.1:80/app"`) {
		t.Errorf("unexpected result %s", js)
	}
}

func TestMCPMaskIP(t *testing.T) {
	for ip, want := range map[string]string{
		"203.0.113.7":         "203.0.113.0/24",
		"::ffff:203.0.113.7":  "203.0.113.0/24",
		"2001:db8:1:2::3":     "2001:db8:1::/48",
		"fe80::1%eth0":        "fe80::/48",
		"203.0.113.7, forged": "unknown",
		"":                    "unknown",
	} {
		if got := mcpMaskIP(ip); got != want {
			t.Errorf("%q: got %q, want %q", ip, got, want)
		}
	}
}

func TestMCPEvents(t *testing.T) {
	store := secevents.New(nil)
	for _, ip := range []string{"203.0.113.7", "203.0.113.8"} {
		store.Record(secevents.Event{Type: secevents.TypeScan, Severity: secevents.SeverityHigh,
			Action: secevents.ActionBanned, IP: ip, Host: "example.com", Detail: "from " + ip})
	}

	masked, err := mcpQueryEvents(store, mcpEventsInput{Search: "example"}, true)
	if err != nil || masked.Total != 2 {
		t.Fatalf("unexpected result %+v %v", masked, err)
	}
	for _, event := range masked.Events {
		if event.Client != "203.0.113.0/24" || event.Detail != "from 203.0.113.0/24" {
			t.Errorf("not masked: %+v", event)
		}
	}
	if found, _ := mcpQueryEvents(store, mcpEventsInput{Search: "203.0.113.7"}, true); found.Total != 0 {
		t.Error("the search reveals a masked address")
	}
	if found, _ := mcpQueryEvents(store, mcpEventsInput{Search: "203.0.113.7"}, false); found.Total != 1 || found.Events[0].Client != "203.0.113.7" {
		t.Errorf("unexpected result %+v", found)
	}
	if store.List()[0].IP != "203.0.113.7" {
		t.Error("the stored events were changed")
	}
	if _, err := mcpQueryEvents(store, mcpEventsInput{Type: "other"}, true); err == nil {
		t.Error("invalid type accepted")
	}
}

func TestProxiesToLocalPort(t *testing.T) {
	for address, want := range map[string]bool{
		"127.0.0.1:5490": true,
		"localhost:5490": true,
		"127.0.0.1:5491": false,
		"10.0.0.5:5490":  false,
		"127.0.0.1":      false,
	} {
		endpoint := &dynamicproxy.ProxyEndpoint{ActiveOrigins: []*loadbalance.Upstream{{OriginIpOrDomain: address}}}
		if got := proxiesToLocalPort(endpoint, 5490); got != want {
			t.Errorf("%s: got %v, want %v", address, got, want)
		}
		endpoint.Disabled = true
		if proxiesToLocalPort(endpoint, 5490) {
			t.Errorf("%s: a disabled host does not lead anywhere", address)
		}
	}
}
