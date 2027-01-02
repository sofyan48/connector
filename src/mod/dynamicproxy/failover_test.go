package dynamicproxy

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
)

// newFailoverTest serves a host with the given upstreams. Weight 1 and 0 make the order of them certain
func newFailoverTest(t *testing.T, plainHTTP bool, origins ...*loadbalance.Upstream) (*httptest.Server, *ProxyEndpoint) {
	t.Helper()
	router := newTestWAFRouter(t)
	router.loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{Logger: router.Option.Logger})
	router.ProxyEndpoints = &EndpointTable{}
	ep, err := router.PrepareProxyRoute(&ProxyEndpoint{
		RootOrMatchingDomain:   "a.test",
		ActiveOrigins:          origins,
		AuthenticationProvider: &AuthenticationProvider{AuthMethod: AuthMethodNone},
	})
	if err != nil {
		t.Fatal(err)
	}
	router.ProxyEndpoints.Store("a.test", ep)
	router.Root = ep
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if plainHTTP {
			router.handleNonTLSRequest(w, r, ep)
			return
		}
		router.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return server, ep
}

// newEchoUpstream answers with the request body, and echoes WebSocket messages
func newEchoUpstream(t *testing.T) (origin string, requests *atomic.Int64) {
	t.Helper()
	requests = &atomic.Int64{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if websocket.IsWebSocketUpgrade(r) {
			upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			if kind, message, err := conn.ReadMessage(); err == nil {
				conn.WriteMessage(kind, message)
			}
			return
		}
		body, _ := io.ReadAll(r.Body)
		w.Write([]byte("echo:" + string(body)))
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://"), requests
}

// closedPort returns an address that refuses connections
func closedPort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

// rawUpstream accepts connections and hands them to handle
func rawUpstream(t *testing.T, handle func(net.Conn)) (origin string, connections *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	connections = &atomic.Int64{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go handle(conn)
		}
	}()
	return listener.Addr().String(), connections
}

func send(t *testing.T, server *httptest.Server, method string, body io.Reader) (*http.Response, string) {
	t.Helper()
	r, err := http.NewRequest(method, server.URL+"/", body)
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "a.test"
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	answer, _ := io.ReadAll(res.Body)
	return res, string(answer)
}

// unknownLength hides the length of a body, so that it is sent in chunks
type unknownLength struct{ io.Reader }

func TestFailoverRequests(t *testing.T) {
	before := failoverConnectTimeout
	failoverConnectTimeout = 200 * time.Millisecond
	defer func() { failoverConnectTimeout = before }()

	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	defer untrusted.Close()
	silent, _ := rawUpstream(t, func(conn net.Conn) { io.Copy(io.Discard, conn) })

	broken := map[string]func() *loadbalance.Upstream{
		"refused": func() *loadbalance.Upstream { return &loadbalance.Upstream{OriginIpOrDomain: closedPort(t)} },
		"unknown name": func() *loadbalance.Upstream {
			return &loadbalance.Upstream{OriginIpOrDomain: "upstream.invalid:80"}
		},
		"invalid certificate": func() *loadbalance.Upstream {
			return &loadbalance.Upstream{OriginIpOrDomain: strings.TrimPrefix(untrusted.URL, "https://"), RequireTLS: true}
		},
		"no TLS answer": func() *loadbalance.Upstream {
			return &loadbalance.Upstream{OriginIpOrDomain: silent, RequireTLS: true}
		},
	}
	large := strings.Repeat("0123456789", 50000)
	requests := map[string]struct {
		method string
		body   func() io.Reader
		answer string
	}{
		"GET":                   {"GET", func() io.Reader { return nil }, "echo:"},
		"POST":                  {"POST", func() io.Reader { return strings.NewReader(large) }, "echo:" + large},
		"POST, unknown length":  {"POST", func() io.Reader { return unknownLength{strings.NewReader(large)} }, "echo:" + large},
		"POST, one byte":        {"POST", func() io.Reader { return unknownLength{strings.NewReader("x")} }, "echo:x"},
		"POST, empty in chunks": {"POST", func() io.Reader { return unknownLength{strings.NewReader("")} }, "echo:"},
	}
	for brokenName, newBroken := range broken {
		for requestName, request := range requests {
			for _, plainHTTP := range []bool{false, true} {
				name := brokenName + "/" + requestName
				if plainHTTP {
					name += "/plain HTTP"
				}
				t.Run(name, func(t *testing.T) {
					origin, received := newEchoUpstream(t)
					first, second := newBroken(), newBroken()
					first.Weight, second.Weight = 1, 1
					server, _ := newFailoverTest(t, plainHTTP, first, second, &loadbalance.Upstream{OriginIpOrDomain: origin})
					res, answer := send(t, server, request.method, request.body())
					if res.StatusCode != 200 || answer != request.answer {
						t.Errorf("got %d with %d bytes", res.StatusCode, len(answer))
					}
					if received.Load() != 1 {
						t.Errorf("upstream got %d requests", received.Load())
					}
				})
			}
		}
	}
}

// The upstream may have acted on a request once it is connected, so it must not be sent again
func TestNoFailoverOnceConnected(t *testing.T) {
	origin, received := newEchoUpstream(t)
	dropping, connections := rawUpstream(t, func(conn net.Conn) {
		conn.Read(make([]byte, 1024))
		conn.Close()
	})
	server, _ := newFailoverTest(t, false, &loadbalance.Upstream{OriginIpOrDomain: dropping, Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: origin})
	for range 2 { //The second one checks that the upstream is not avoided
		if res, _ := send(t, server, "POST", strings.NewReader("order")); res.StatusCode != 521 {
			t.Errorf("got %d", res.StatusCode)
		}
	}
	if received.Load() != 0 || connections.Load() != 2 {
		t.Errorf("other upstream got %d requests, dropping one %d", received.Load(), connections.Load())
	}
}

// A slow answer is not a failed connection
func TestFailoverTimeoutEndsWithConnection(t *testing.T) {
	before := failoverConnectTimeout
	failoverConnectTimeout = 100 * time.Millisecond
	defer func() { failoverConnectTimeout = before }()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		w.Write([]byte("slow"))
	}))
	defer slow.Close()
	origin, _ := newEchoUpstream(t)
	server, _ := newFailoverTest(t, false, &loadbalance.Upstream{OriginIpOrDomain: strings.TrimPrefix(slow.URL, "http://"), Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: origin})
	if res, answer := send(t, server, "GET", nil); res.StatusCode != 200 || answer != "slow" {
		t.Errorf("got %d %q", res.StatusCode, answer)
	}
}

func TestUnreachableUpstreamIsAvoided(t *testing.T) {
	before := failoverConnectTimeout
	failoverConnectTimeout = 100 * time.Millisecond
	defer func() { failoverConnectTimeout = before }()
	silent, connections := rawUpstream(t, func(conn net.Conn) { io.Copy(io.Discard, conn) })
	origin, _ := newEchoUpstream(t)
	server, _ := newFailoverTest(t, false, &loadbalance.Upstream{OriginIpOrDomain: silent, RequireTLS: true, Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: origin})
	for range 5 {
		if res, _ := send(t, server, "GET", nil); res.StatusCode != 200 {
			t.Errorf("got %d", res.StatusCode)
		}
	}
	if connections.Load() != 1 {
		t.Errorf("tried %d times", connections.Load())
	}
}

func TestFailoverLimits(t *testing.T) {
	origin, received := newEchoUpstream(t)
	t.Run("all upstreams are down", func(t *testing.T) {
		for _, plainHTTP := range []bool{false, true} {
			for _, count := range []int{1, 2} {
				origins := []*loadbalance.Upstream{}
				for range count {
					origins = append(origins, &loadbalance.Upstream{OriginIpOrDomain: closedPort(t), Weight: 1})
				}
				server, _ := newFailoverTest(t, plainHTTP, origins...)
				for range 2 {
					if res, answer := send(t, server, "POST", strings.NewReader("x")); res.StatusCode != 521 || answer == "" {
						t.Errorf("plain HTTP %v, %d upstreams: got %d with %d bytes", plainHTTP, count, res.StatusCode, len(answer))
					}
				}
			}
		}
	})
	t.Run("automatic fallback is disabled", func(t *testing.T) {
		server, ep := newFailoverTest(t, false, &loadbalance.Upstream{OriginIpOrDomain: closedPort(t), Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: origin})
		ep.DisableAutoFallback = true
		for range 2 {
			if res, _ := send(t, server, "GET", nil); res.StatusCode != 521 {
				t.Errorf("got %d", res.StatusCode)
			}
		}
		if received.Load() != 0 {
			t.Error("used the other upstream")
		}
	})
}

func TestFailoverMovesStickySession(t *testing.T) {
	origin, _ := newEchoUpstream(t)
	server, ep := newFailoverTest(t, false, &loadbalance.Upstream{OriginIpOrDomain: closedPort(t), Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: origin})
	ep.UseStickySession = true
	res, _ := send(t, server, "GET", nil)
	cookies := res.Cookies()
	if res.StatusCode != 200 || len(cookies) != 1 {
		t.Fatalf("got %d with cookies %v", res.StatusCode, cookies)
	}
	r := httptest.NewRequest("GET", "http://a.test/", nil)
	r.AddCookie(cookies[0])
	w := httptest.NewRecorder()
	picked, err := ep.parent.loadBalancer.GetRequestUpstreamTarget(w, r, ep.ActiveOrigins, "", true, false)
	if err != nil || picked.OriginIpOrDomain != origin || len(w.Result().Cookies()) != 0 {
		t.Errorf("session is for %v, %v", picked, err)
	}
}

func TestFailoverWebSocket(t *testing.T) {
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	defer untrusted.Close()
	for name, broken := range map[string]*loadbalance.Upstream{
		"refused":             {OriginIpOrDomain: closedPort(t), Weight: 1},
		"invalid certificate": {OriginIpOrDomain: strings.TrimPrefix(untrusted.URL, "https://"), RequireTLS: true, Weight: 1},
	} {
		for _, raw := range []bool{false, true} {
			for _, plainHTTP := range []bool{false, true} {
				origin, received := newEchoUpstream(t)
				server, ep := newFailoverTest(t, plainHTTP, &loadbalance.Upstream{OriginIpOrDomain: broken.OriginIpOrDomain, RequireTLS: broken.RequireTLS, Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: origin})
				ep.EnableWebsocketRawForwarding = raw
				dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second, NetDial: func(network, _ string) (net.Conn, error) {
					return net.Dial(network, strings.TrimPrefix(server.URL, "http://"))
				}}
				conn, res, err := dialer.Dial("ws://a.test/", nil)
				if err != nil {
					t.Errorf("%s, raw %v, plain HTTP %v: %v %v", name, raw, plainHTTP, err, res)
					continue
				}
				conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				conn.WriteMessage(websocket.TextMessage, []byte("hello"))
				if _, message, err := conn.ReadMessage(); err != nil || string(message) != "hello" {
					t.Errorf("%s, raw %v: got %q %v", name, raw, message, err)
				}
				conn.Close()
				if received.Load() != 1 {
					t.Errorf("%s, raw %v: upstream got %d requests", name, raw, received.Load())
				}
			}
		}
	}
}

// The open WebSocket connection counts, so the other upstream gets the requests meanwhile
func TestLeastConnectionsCountsWebSockets(t *testing.T) {
	for _, plainHTTP := range []bool{false, true} {
		first, firstReceived := newEchoUpstream(t)
		second, secondReceived := newEchoUpstream(t)
		//Never used, and must not count as busy or idle after the failover
		dead := &loadbalance.Upstream{OriginIpOrDomain: closedPort(t), Weight: 1}
		server, ep := newFailoverTest(t, plainHTTP, dead, &loadbalance.Upstream{OriginIpOrDomain: first, Weight: 1}, &loadbalance.Upstream{OriginIpOrDomain: second, Weight: 1})
		ep.LoadBalanceAlgorithm = loadbalance.AlgorithmLeastConnections
		dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second, NetDial: func(network, _ string) (net.Conn, error) {
			return net.Dial(network, strings.TrimPrefix(server.URL, "http://"))
		}}
		conn, _, err := dialer.Dial("ws://a.test/", nil)
		if err != nil {
			t.Fatal(err)
		}
		busy, idle := firstReceived, secondReceived
		if secondReceived.Load() == 1 {
			busy, idle = secondReceived, firstReceived
		}
		for range 6 {
			send(t, server, "GET", nil)
		}
		if busy.Load() != 1 || idle.Load() != 6 {
			t.Errorf("plain HTTP %v, connection is open: busy one got %d, idle one %d", plainHTTP, busy.Load(), idle.Load())
		}

		conn.Close()
		time.Sleep(200 * time.Millisecond)
		for range 6 {
			send(t, server, "GET", nil)
		}
		if busy.Load() != 4 || idle.Load() != 9 {
			t.Errorf("plain HTTP %v, connection is closed: got %d and %d", plainHTTP, busy.Load(), idle.Load())
		}
	}
}
