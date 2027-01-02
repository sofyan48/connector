package uptime

import (
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/info/logger"
)

// This test reproduces GitHub issue #1241: getWebsiteStatus used to leak one
// upstream TCP connection per call because it built a fresh keep-alive
// http.Transport every time and never closed/reused it. It verifies that
// every connection opened by a check is closed again shortly after.
func TestGetWebsiteStatusClosesConnections(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer server.Close()

	var opened, closed int64
	var mu sync.Mutex
	seen := map[string]bool{}
	server.Config.ConnState = func(c net.Conn, state http.ConnState) {
		key := c.RemoteAddr().String()
		switch state {
		case http.StateNew:
			mu.Lock()
			if !seen[key] {
				seen[key] = true
				atomic.AddInt64(&opened, 1)
			}
			mu.Unlock()
		case http.StateClosed:
			atomic.AddInt64(&closed, 1)
		}
	}

	m := &Monitor{Config: &Config{}}

	const n = 5
	for i := 0; i < n; i++ {
		code, err := m.getWebsiteStatus(server.URL, false, 2*time.Second, "GET")
		if err != nil {
			t.Fatalf("check %d failed: %v", i, err)
		}
		if code != http.StatusOK {
			t.Fatalf("check %d unexpected status: %d", i, code)
		}
	}

	// Give the transport a moment to finish tearing down the connection.
	time.Sleep(300 * time.Millisecond)

	closedNow := atomic.LoadInt64(&closed)
	if closedNow < n {
		t.Fatalf("expected at least %d closed connections after %d checks, got %d closed (opened=%d) - connections are leaking", n, n, closedNow, atomic.LoadInt64(&opened))
	}
}

// An invalid upstream URL makes http.NewRequest return a nil request.
// getWebsiteStatus must return an error instead of panicking (nil deref).
func TestGetWebsiteStatusInvalidURL(t *testing.T) {
	m := &Monitor{Config: &Config{}}
	for _, u := range []string{"http://exa mple.com", "http://host\x7f/", "://bad", "http://[::1"} {
		status, err := m.getWebsiteStatus(u, false, time.Second, "GET")
		if err == nil {
			t.Errorf("expected error for %q, got status %d", u, status)
		}
	}
	if _, err := m.getWebsiteStatus("http://127.0.0.1:1/", false, time.Second, "BAD METHOD"); err == nil {
		t.Errorf("expected error for invalid method")
	}
}

// OnCheck gets the status code of answers, and 0 if there was none
func TestOnCheck(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	records := make(chan Record, 2)
	_, err := NewUptimeMonitor(&Config{
		Targets: []*Target{
			{ID: "up", URL: server.URL, Protocol: "http"},
			{ID: "down", URL: closed.URL, Protocol: "http"},
		},
		Interval: 300,
		OnCheck:  func(record Record) { records <- record },
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case record := <-records:
			if want := map[string]int{"up": 404, "down": 0}[record.ID]; record.StatusCode != want {
				t.Errorf("%s: got status %d, want %d", record.ID, record.StatusCode, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("no result")
		}
	}
}

// A target must not stay offline once it is not monitored anymore, as no check would bring it back
func TestRemovedTargetIsOnline(t *testing.T) {
	arrived, release := make(chan bool, 10), make(chan bool)
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- true
		<-release
		panic(http.ErrAbortHandler)
	}))
	defer failing.Close()
	var mutex sync.Mutex
	states := map[string]bool{}
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	removed := &Target{ID: "removed", URL: failing.URL, Protocol: "http"}
	kept := &Target{ID: "kept", URL: "http://kept.invalid", Protocol: "http"}
	m := &Monitor{
		Config: &Config{Logger: log, Targets: []*Target{removed, kept}, OnlineStateNotify: func(url string, isOnline bool) {
			mutex.Lock()
			defer mutex.Unlock()
			states[url] = isOnline
		}},
		//A first failed check is not reported
		OnlineStatusLog: map[string][]*Record{"removed": {{}}, "kept": {{}}},
	}
	check := func(step string, want map[string]bool) {
		t.Helper()
		mutex.Lock()
		defer mutex.Unlock()
		if !maps.Equal(states, want) {
			t.Errorf("%s: got %v, want %v", step, states, want)
		}
	}

	m.notifyState(removed, false)
	m.notifyState(kept, false)
	check("both are offline", map[string]bool{removed.URL: false, kept.URL: false})

	//Removed while a check of it is running, which fails afterwards
	done := make(chan bool)
	go func() {
		m.getWebsiteStatusWithLatency(removed, 10*time.Second)
		close(done)
	}()
	<-arrived
	m.SetTargets([]*Target{kept})
	check("one was removed", map[string]bool{removed.URL: true, kept.URL: false})
	close(release)
	<-done
	check("its last check failed", map[string]bool{removed.URL: true, kept.URL: false})
}
