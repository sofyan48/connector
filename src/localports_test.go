package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sofyan48/connector/mod/auth/sso/zorxauth"
	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/database/dbinc"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/info/logger"
	"github.com/sofyan48/connector/mod/mcpserver"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHostsFollowLocalPorts(t *testing.T) {
	oldRouter, oldBalancer, oldFolder, oldLogger := dynamicProxyRouter, loadBalancer, CONF_HTTP_PROXY, SystemWideLogger
	oldAuth, oldMCP := zorxAuthRouter, mcpServer
	defer func() {
		dynamicProxyRouter, loadBalancer, CONF_HTTP_PROXY, SystemWideLogger = oldRouter, oldBalancer, oldFolder, oldLogger
		zorxAuthRouter, mcpServer = oldAuth, oldMCP
	}()
	CONF_HTTP_PROXY = t.TempDir()
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	SystemWideLogger = log
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"), dbinc.BackendBoltDB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{SystemUUID: "test", Logger: log})
	defer loadBalancer.Close()
	if dynamicProxyRouter, err = dynamicproxy.NewDynamicProxy(dynamicproxy.RouterOption{LoadBalancer: loadBalancer}); err != nil {
		t.Fatal(err)
	}
	zorxAuthRouter = zorxauth.NewAuthRouter(db, log)
	defer zorxAuthRouter.Close()
	mcpServer = mcpserver.New(mcpserver.Options{Database: db, Logger: log, Register: func(*mcp.Server) {}, SSO: zorxAuthRouter})
	defer mcpServer.Close()
	connectLocalPorts()

	//Kept open until all are chosen, so that they differ
	ports, listeners := []int{}, []net.Listener{}
	for range 5 {
		listener, err := net.Listen("tcp", ":0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, listener)
		ports = append(ports, listener.Addr().(*net.TCPAddr).Port)
	}
	mcpPort, authPort, newMCPPort, newAuthPort, busyPort := ports[0], ports[1], ports[2], ports[3], ports[4]
	for _, listener := range listeners[:4] {
		listener.Close()
	}
	defer listeners[4].Close()

	post := func(handler http.HandlerFunc, form url.Values) string {
		r := httptest.NewRequest("POST", "/", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler(w, r)
		return w.Body.String()
	}
	setMCP := func(enabled bool, port int) string {
		return post(HandleSetMCP, url.Values{"enabled": {strconv.FormatBool(enabled)}, "port": {strconv.Itoa(port)}, "mask": {"true"}, "oauth": {"false"}})
	}
	setAuth := func(enabled bool, port int) string {
		return post(zorxAuthRouter.HandleGatewaySettings, url.Values{"gatewayEnabled": {strconv.FormatBool(enabled)}, "gatewayPort": {strconv.Itoa(port)}})
	}
	succeed := func(answer string) {
		t.Helper()
		if !strings.Contains(answer, "OK") {
			t.Fatal(answer)
		}
	}
	succeed(setMCP(true, mcpPort))
	succeed(setAuth(true, authPort))

	add := func(domain string, target string, disabled bool) {
		t.Helper()
		endpoint := dynamicproxy.GetDefaultProxyEndpoint()
		endpoint.RootOrMatchingDomain, endpoint.Disabled = domain, disabled
		endpoint.ActiveOrigins = []*loadbalance.Upstream{{OriginIpOrDomain: target, Weight: 1, RespTimeout: 5000}}
		prepared, err := dynamicProxyRouter.PrepareProxyRoute(&endpoint)
		if err != nil {
			t.Fatal(err)
		}
		if err := dynamicProxyRouter.AddProxyRouteToRuntime(prepared); err != nil {
			t.Fatal(err)
		}
	}
	add("mcp.example.com", "127.0.0.1:"+strconv.Itoa(mcpPort), false)
	add("off.example.com", "localhost:"+strconv.Itoa(mcpPort), true)
	add("auth.example.com", "localhost:"+strconv.Itoa(authPort), false)
	add("other.example.com", "10.0.0.5:"+strconv.Itoa(mcpPort), false)
	expect := func(domain string, target string) {
		t.Helper()
		endpoint, err := dynamicProxyRouter.LoadProxy(domain)
		if err != nil {
			t.Fatal(err)
		}
		if origin := endpoint.ActiveOrigins[0]; origin.OriginIpOrDomain != target || origin.RespTimeout != 5000 {
			t.Errorf("%s leads to %s, want %s", domain, origin.OriginIpOrDomain, target)
		}
	}

	//Refused, without any change
	for _, answer := range []string{setMCP(true, authPort), setMCP(true, busyPort), setAuth(true, mcpPort), setAuth(true, busyPort)} {
		if !strings.Contains(answer, "choose another one") {
			t.Errorf("accepted a port that is in use: %s", answer)
		}
	}
	expect("mcp.example.com", "127.0.0.1:"+strconv.Itoa(mcpPort))
	expect("auth.example.com", "localhost:"+strconv.Itoa(authPort))
	if mcpServer.Settings().Port != mcpPort || zorxAuthRouter.GatewayPort() != authPort {
		t.Error("a refused port was saved")
	}

	succeed(setMCP(true, mcpPort)) //Its own port is not in use by something else
	succeed(setMCP(true, newMCPPort))
	expect("mcp.example.com", "127.0.0.1:"+strconv.Itoa(newMCPPort))
	expect("off.example.com", "localhost:"+strconv.Itoa(newMCPPort))
	expect("auth.example.com", "localhost:"+strconv.Itoa(authPort))
	expect("other.example.com", "10.0.0.5:"+strconv.Itoa(mcpPort))

	succeed(setAuth(true, newAuthPort))
	expect("auth.example.com", "localhost:"+strconv.Itoa(newAuthPort))
	expect("mcp.example.com", "127.0.0.1:"+strconv.Itoa(newMCPPort))

	//Also while they are off
	succeed(setMCP(false, mcpPort))
	expect("mcp.example.com", "127.0.0.1:"+strconv.Itoa(mcpPort))
	if files, _ := filepath.Glob(filepath.Join(CONF_HTTP_PROXY, "*")); len(files) != 3 {
		t.Errorf("saved %v", files)
	}
}
