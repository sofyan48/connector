package dpcore

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

// startCountingUpstream returns an upstream that reports the SNI and protocol it
// was reached with, and the number of connections opened to it
func startCountingUpstream(t *testing.T, useTLS bool) (*url.URL, *atomic.Int32) {
	t.Helper()
	opened := &atomic.Int32{}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			w.Header().Set("X-Sni", r.TLS.ServerName)
		}
		w.Header().Set("X-Proto", r.Proto)
		w.Write([]byte("ok"))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	if useTLS {
		srv.EnableHTTP2 = true
		srv.StartTLS()
	} else {
		srv.Start()
	}
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return target, opened
}

func proxyOnce(t *testing.T, core *ReverseProxy, target *url.URL, host string, forceHTTP11 bool) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	status, err := core.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/", nil), &ResponseRewriteRuleSet{
		ProxyDomain:  target.Host,
		OriginalHost: host,
		UseTLS:       target.Scheme == "https",
		ForceHTTP11:  forceHTTP11,
	})
	if err != nil || status != http.StatusOK {
		t.Fatalf("request to %s failed: status %d, error %v", host, status, err)
	}
	return w
}

// Requests that need another transport than the shared one used to open a new
// upstream connection each, and left it idle for 30 seconds
func TestTransportVariantsReuseConnections(t *testing.T) {
	for _, tc := range []struct {
		name        string
		useTLS      bool
		forceHTTP11 bool
	}{
		{"force HTTP/1.1", false, true},
		{"HTTPS upstream by IP", true, false},
		{"HTTPS upstream by IP, force HTTP/1.1", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, opened := startCountingUpstream(t, tc.useTLS)
			core := NewDynamicProxyCore(target, "", &DpcoreOptions{IgnoreTLSVerification: true})
			for i := 0; i < 20; i++ {
				w := proxyOnce(t, core, target, "app.example.com", tc.forceHTTP11)
				if tc.useTLS && w.Header().Get("X-Sni") != "app.example.com" {
					t.Fatalf("wrong SNI %q", w.Header().Get("X-Sni"))
				}
				if tc.forceHTTP11 && w.Header().Get("X-Proto") != "HTTP/1.1" {
					t.Fatalf("wrong protocol %q", w.Header().Get("X-Proto"))
				}
			}
			if n := opened.Load(); n != 1 {
				t.Fatalf("20 sequential requests opened %d connections, want 1", n)
			}
		})
	}
}

// A connection must never be shared between hosts, the upstream picks the
// certificate and often the site by SNI
func TestTransportVariantsKeepSNIPerHost(t *testing.T) {
	target, opened := startCountingUpstream(t, true)
	core := NewDynamicProxyCore(target, "", &DpcoreOptions{IgnoreTLSVerification: true})
	for i := 0; i < 3; i++ {
		for _, host := range []string{"a.example.com", "b.example.com"} {
			if sni := proxyOnce(t, core, target, host, false).Header().Get("X-Sni"); sni != host {
				t.Fatalf("request for %s used SNI %q", host, sni)
			}
		}
	}
	if n := opened.Load(); n != 2 {
		t.Fatalf("2 hosts opened %d connections, want 2", n)
	}
}

func TestTransportCacheIsBounded(t *testing.T) {
	cache := transportCache{}
	base := newBaseTransport(&DpcoreOptions{})
	first := cache.get(transportKey{base: base, serverName: "first"})
	for i := 0; i < maxTransportVariants*2; i++ {
		cache.get(transportKey{base: base, serverName: fmt.Sprint(i)})
		if cache.get(transportKey{base: base, serverName: "first"}) != first {
			t.Fatal("a variant in use was evicted")
		}
	}
	if len(cache.entries) != maxTransportVariants || cache.order.Len() != maxTransportVariants {
		t.Fatalf("cache holds %d entries, want %d", len(cache.entries), maxTransportVariants)
	}
}

func TestDefaultResponseHeaderTimeout(t *testing.T) {
	previous := defaultResponseHeaderTimeout
	defer SetDefaultResponseHeaderTimeout(previous)
	SetDefaultResponseHeaderTimeout(50 * time.Millisecond)

	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	target, _ := url.Parse(srv.URL)

	core := NewDynamicProxyCore(target, "", &DpcoreOptions{})
	start := time.Now()
	_, err := core.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "http://a.example.com/", nil), &ResponseRewriteRuleSet{})
	if err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("a hanging upstream must time out, got error %v after %v", err, time.Since(start))
	}

	//The setting of an upstream wins
	if got := newBaseTransport(&DpcoreOptions{ResponseHeaderTimeout: 7000}).ResponseHeaderTimeout; got != 7*time.Second {
		t.Fatalf("upstream timeout is %v, want 7s", got)
	}
}
