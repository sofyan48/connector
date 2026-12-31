package dynamicproxy

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
)

// The threat detection has to see requests and responses on all request paths, without changing them
func TestThreatDetection(t *testing.T) {
	const leak = "You have an error in your SQL syntax; check the manual that corresponds to your MySQL server version"
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/html")
		if strings.HasSuffix(r.URL.Path, "/stream") {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: first\n\n")
			w.(http.Flusher).Flush()
			<-release
			return
		}
		fmt.Fprintf(w, "%s|%s", leak, body)
	}))
	defer upstream.Close()
	origin := strings.TrimPrefix(upstream.URL, "http://")

	for _, path := range []string{"main", "plain HTTP", "virtual directory", "default site"} {
		for _, mode := range []string{threatdetect.ModeOff, threatdetect.ModePreview, "unknown"} {
			t.Run(path+" "+mode, func(t *testing.T) {
				router := newTestWAFRouter(t)
				router.loadBalancer = loadbalance.NewLoadBalancer(&loadbalance.Options{Logger: router.Option.Logger})
				router.SecurityEvents = secevents.New(nil)
				router.threatDetector = threatdetect.New(router.handleThreat, router.logThreatDetection)
				ep := &ProxyEndpoint{
					RootOrMatchingDomain: "test.local",
					ActiveOrigins:        []*loadbalance.Upstream{{OriginIpOrDomain: origin}},
					ThreatDetection:      threatdetect.Config{Mode: mode},
					DefaultSiteOption:    DefaultSite_ReverseProxy,

					AuthenticationProvider: &AuthenticationProvider{AuthMethod: AuthMethodNone},
				}
				if path == "virtual directory" {
					ep.VirtualDirectories = []*VirtualDirectoryEndpoint{{MatchingPath: "/vdir/", Domain: origin}}
				}
				ep = CopyEndpoint(ep) //The setting has to survive a config update
				ep, err := router.PrepareProxyRoute(ep)
				if err != nil {
					t.Fatal(err)
				}
				router.ProxyEndpoints = &EndpointTable{}
				router.Root = ep
				if path != "default site" {
					router.ProxyEndpoints.Store("test.local", ep)
				}
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if path == "plain HTTP" {
						router.handleNonTLSRequest(w, r, ep)
					} else {
						router.mux.ServeHTTP(w, r)
					}
				}))
				defer server.Close()

				send := func(method string, target string, body string) *http.Response {
					r, _ := http.NewRequest(method, server.URL+"/vdir"+target, strings.NewReader(body))
					r.Host = "test.local"
					r.Header.Set("Content-Type", "application/json")
					res, err := http.DefaultClient.Do(r)
					if err != nil {
						t.Fatal(err)
					}
					return res
				}

				body := `{"password":"hunter2","file":"../../../../etc/passwd","note":"` + strings.Repeat("a", 100000) + `"}`
				res := send("POST", "/login?token=secret", body)
				got, _ := io.ReadAll(res.Body)
				res.Body.Close()
				if string(got) != leak+"|"+body {
					t.Fatalf("traffic changed: status %d, %d bytes", res.StatusCode, len(got))
				}

				want := []string{}
				if mode == threatdetect.ModePreview {
					want = []string{"threat Local file inclusion", "dataleak SQL error leak"}
				}
				found := []string{}
				for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
					found = found[:0]
					for _, e := range router.SecurityEvents.List() {
						found = append(found, string(e.Type)+" "+e.Rule)
						text := fmt.Sprintf("%+v", e)
						if e.Action != secevents.ActionPreview || e.Host != "test.local" || e.Path != "/vdir/login" || e.IP != "127.0.0.1" ||
							strings.Contains(text, "secret") || strings.Contains(text, "hunter2") {
							t.Fatalf("unexpected details: %+v", e)
						}
					}
					if len(want) == 0 {
						time.Sleep(100 * time.Millisecond)
						break
					}
					if slices.Contains(found, want[0]) && slices.Contains(found, want[1]) {
						break
					}
				}
				for _, name := range want {
					if !slices.Contains(found, name) {
						t.Errorf("got %v, want %v", found, want)
					}
				}
				if len(want) == 0 && len(router.SecurityEvents.List()) != 0 {
					t.Errorf("got %v although it is off", router.SecurityEvents.List())
				}

				//The first part of a stream must arrive while the upstream keeps it open
				res = send("GET", "/stream", "")
				first := make([]byte, len("data: first\n\n"))
				arrived := make(chan error, 1)
				go func() {
					_, err := io.ReadFull(res.Body, first)
					arrived <- err
				}()
				select {
				case err := <-arrived:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(5 * time.Second):
					t.Error("stream is held back")
				}
				release <- struct{}{}
				res.Body.Close()
			})
		}
	}
}
