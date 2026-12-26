package streamproxy

import (
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func newTestInstance(allow func(net.Conn) bool) *ProxyRelayInstance {
	return &ProxyRelayInstance{
		Name:                        "test",
		aTobAccumulatedByteTransfer: new(int64),
		bToaAccumulatedByteTransfer: new(int64),
		parent:                      &Manager{Options: &Options{AccessControlHandler: allow}},
	}
}

// freeAddr returns a loopback address that nothing listens on
func freeAddr(t *testing.T, network string) string {
	t.Helper()
	if network == "udp" {
		conn, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		return conn.LocalAddr().String()
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func dialRetry(t *testing.T, addr string) net.Conn {
	t.Helper()
	for range 100 {
		if conn, err := net.Dial("tcp", addr); err == nil {
			return conn
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("proxy on %s did not start", addr)
	return nil
}

func eventually(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for range 300 {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

// The access check used to run in the accept loop and paused it for 300ms per
// rejected connection, so a blocked client could lock out everyone else
func TestBlockedClientsDoNotDelayOthers(t *testing.T) {
	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		for {
			conn, err := upstream.Accept()
			if err != nil {
				return
			}
			conn.Write([]byte("hello"))
			conn.Close()
		}
	}()

	const blocked = 20
	var seen atomic.Int32
	c := newTestInstance(func(net.Conn) bool { return seen.Add(1) > blocked })
	addr, stop := freeAddr(t, "tcp"), make(chan bool)
	go c.Port2host(addr, upstream.Addr().String(), stop)
	defer func() { stop <- true }()

	start := time.Now()
	for range blocked {
		conn := dialRetry(t, addr)
		defer conn.Close()
	}
	eventually(t, "blocked clients to be checked", func() bool { return seen.Load() >= blocked })

	conn := dialRetry(t, addr)
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if got, _ := io.ReadAll(conn); string(got) != "hello" {
		t.Fatalf("allowed client got %q", got)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("allowed client had to wait %v", elapsed)
	}
}

func TestRetryBackoff(t *testing.T) {
	retry := retryBackoff{}
	start := time.Now()
	for range 4 {
		retry.wait() //5 + 10 + 20 + 40ms
	}
	if elapsed := time.Since(start); elapsed < 75*time.Millisecond {
		t.Fatalf("4 retries took only %v", elapsed)
	}
	retry.delay = maxRetryDelay / 2
	retry.wait()
	retry.wait()
	if retry.delay != maxRetryDelay {
		t.Fatalf("delay is %v, want the maximum", retry.delay)
	}
	if retry.reset(); retry.delay != 0 {
		t.Fatal("a success must reset the delay")
	}
}

func TestUDPSessionLimit(t *testing.T) {
	previous := maxUDPSessions
	maxUDPSessions = 3
	defer func() { maxUDPSessions = previous }()

	upstream, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		buf := make([]byte, 100)
		for {
			n, addr, err := upstream.ReadFrom(buf)
			if err != nil {
				return
			}
			upstream.WriteTo(buf[:n], addr)
		}
	}()

	c := newTestInstance(nil)
	addr, stop, done := freeAddr(t, "udp"), make(chan bool), make(chan error, 1)
	go func() { done <- c.ForwardUDP(addr, upstream.LocalAddr().String(), stop) }()

	echo := func(conn net.Conn, timeout time.Duration) bool {
		conn.Write([]byte("ping"))
		conn.SetReadDeadline(time.Now().Add(timeout))
		n, err := conn.Read(make([]byte, 100))
		return err == nil && n == 4
	}
	clients := []net.Conn{}
	for range 4 {
		conn, err := net.Dial("udp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		clients = append(clients, conn)
	}
	for i, conn := range clients[:3] {
		eventually(t, "a session below the limit", func() bool { return echo(conn, 200*time.Millisecond) })
		if got := c.udpSessions.Load(); got != int64(i+1) {
			t.Fatalf("%d sessions, want %d", got, i+1)
		}
	}
	if echo(clients[3], 300*time.Millisecond) {
		t.Fatal("a client above the limit was served")
	}
	if !echo(clients[0], 2*time.Second) {
		t.Fatal("a known client must still be served at the limit")
	}

	//Sessions are released when the proxy stops
	stop <- true
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	eventually(t, "sessions to be released", func() bool { return c.udpSessions.Load() == 0 })
}

func TestInvalidUDPTargetReleasesPort(t *testing.T) {
	addr := freeAddr(t, "udp")
	if err := newTestInstance(nil).ForwardUDP(addr, "127.0.0.1:notaport", make(chan bool)); err == nil {
		t.Fatal("expected an error")
	}
	conn, err := net.ListenPacket("udp", addr)
	if err != nil {
		t.Fatalf("the listening port is still in use: %v", err)
	}
	conn.Close()
}
