package dynamicproxy

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sofyan48/connector/mod/dynamicproxy/bodyguard"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
)

// newForwardingTest serves hosts, given as name and upstream. The upstream "self" is the server itself
func newForwardingTest(t *testing.T, hosts map[string]string) (server *httptest.Server, handled *atomic.Int64) {
	t.Helper()
	router := newTestWAFRouter(t)
	router.Option.HostUUID = "test-node"
	router.loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{Logger: router.Option.Logger})
	router.ProxyEndpoints = &EndpointTable{}
	handled = &atomic.Int64{}
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handled.Add(1)
		router.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	for name, origin := range hosts {
		if origin == "self" {
			origin = strings.TrimPrefix(server.URL, "http://")
		}
		ep := &ProxyEndpoint{
			RootOrMatchingDomain:   name,
			ActiveOrigins:          []*loadbalance.Upstream{{OriginIpOrDomain: origin, SkipWebSocketOriginCheck: true}},
			VirtualDirectories:     []*VirtualDirectoryEndpoint{{MatchingPath: "/vdir/", Domain: origin + "/vdir/"}},
			AuthenticationProvider: &AuthenticationProvider{AuthMethod: AuthMethodNone},
		}
		ep, err := router.PrepareProxyRoute(ep)
		if err != nil {
			t.Fatal(err)
		}
		router.ProxyEndpoints.Store(name, ep)
		router.Root = ep
	}
	return server, handled
}

func TestForwardingLoop(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, r.Header.Get(loopHeader))
	}))
	defer upstream.Close()
	origin := strings.TrimPrefix(upstream.URL, "http://")

	tests := map[string]struct {
		hosts  map[string]string
		host   string
		path   string
		status int
		body   string
	}{
		"hosts point to each other": {hosts: map[string]string{"a.test": "b.test", "b.test": "a.test"}, host: "a.test", status: 508},
		"three hosts in a circle":   {hosts: map[string]string{"a.test": "b.test", "b.test": "c.test", "c.test": "a.test"}, host: "a.test", status: 508},
		"host points to Connector":  {hosts: map[string]string{"a.test": "self"}, host: "a.test", status: 508},
		"virtual directory":         {hosts: map[string]string{"a.test": "self"}, host: "a.test", path: "vdir/", status: 508},
		"default site":              {hosts: map[string]string{"a.test": "self"}, host: "unknown.test", status: 508},
		"chain of hosts": {hosts: map[string]string{"a.test": "b.test", "b.test": "c.test", "c.test": origin}, host: "a.test", status: 200,
			body: "other, connector-test-node, connector-test-node, connector-test-node"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			server, handled := newForwardingTest(t, test.hosts)
			r, _ := http.NewRequest("GET", server.URL+"/"+test.path, nil)
			r.Host = test.host
			//Of a proxy in front of Connector
			r.Header.Set(loopHeader, "other")
			client := &http.Client{Timeout: 10 * time.Second}
			res, err := client.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != test.status || test.body != "" && string(body) != test.body {
				t.Errorf("got %d %q", res.StatusCode, body)
			}
			if handled.Load() > maxForwards+1 {
				t.Errorf("forwarded %d times", handled.Load())
			}
		})
	}
}

func TestWebSocketLoop(t *testing.T) {
	server, handled := newForwardingTest(t, map[string]string{"a.test": "self"})
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second, NetDial: func(network, _ string) (net.Conn, error) {
		return net.Dial(network, strings.TrimPrefix(server.URL, "http://"))
	}}
	conn, res, err := dialer.Dial("ws://a.test/", nil)
	if err == nil {
		conn.Close()
		t.Fatal("connected")
	}
	if res == nil || res.StatusCode != 508 || handled.Load() > maxForwards+1 {
		t.Errorf("got %v %v, forwarded %d times", res, err, handled.Load())
	}
}

// The client gets 408, and not an error page that blames the upstream
func TestStalledUpload(t *testing.T) {
	before := bodyguard.Timeout
	bodyguard.Timeout = 200 * time.Millisecond
	defer func() { bodyguard.Timeout = before }()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.Copy(io.Discard, r.Body) }))
	defer upstream.Close()
	server, _ := newForwardingTest(t, map[string]string{"a.test": strings.TrimPrefix(upstream.URL, "http://")})

	for _, path := range []string{"/", "/vdir/"} {
		for name, start := range map[string]string{"application/octet-stream": "x", "application/json": `{"a":"` + strings.Repeat("x", 9000)} {
			conn, err := net.Dial("tcp", strings.TrimPrefix(server.URL, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: a.test\r\nContent-Type: %s\r\nContent-Length: 1000000\r\n\r\n%s", path, name, start)
			answer, err := io.ReadAll(conn)
			if err != nil || !strings.HasPrefix(string(answer), "HTTP/1.1 408 ") {
				t.Errorf("%s %s: got %q %v", path, name, answer, err)
			}
		}
	}
}
