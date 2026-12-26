package plugins

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/plugins/connector_plugin"
)

// startSniffPlugin runs a fake plugin sniff endpoint on 127.0.0.1 and returns a
// Plugin that points at it, plus a counter of how many times the ingress was hit.
func startSniffPlugin(t *testing.T, sniff http.HandlerFunc) (*Plugin, *int, func()) {
	t.Helper()
	ingressHits := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/sniff/", sniff)
	mux.HandleFunc("/ingress/", func(w http.ResponseWriter, r *http.Request) {
		ingressHits++
		w.WriteHeader(http.StatusOK)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	p := &Plugin{
		Enabled:      true,
		AssignedPort: ln.Addr().(*net.TCPAddr).Port,
		Spec: &connector_plugin.IntroSpect{
			ID:                    "org.example.sniffer",
			DynamicCaptureSniff:   "/sniff",
			DynamicCaptureIngress: "/ingress",
		},
	}
	p.StartDynamicForwardRouter()
	return p, &ingressHits, func() { srv.Close() }
}

func TestHandleDynamicRoute_DenyWithDefaultStatus(t *testing.T) {
	p, ingressHits, stop := startSniffPlugin(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(connector_plugin.ControlStatusCode_DENY))
	})
	defer stop()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://example.com/admin?id=1%20OR%201=1", nil)
	handled, denial := p.HandleDynamicRoute(rec, req, "203.0.113.5")
	if !handled {
		t.Fatal("deny must count as handled so no other plugin or upstream sees the request")
	}
	if denial == nil || denial.Status != http.StatusForbidden || denial.Reason != "" {
		t.Fatalf("deny must be reported for logging with its status, got %+v", denial)
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 by default, got %d", rec.Code)
	}
	if *ingressHits != 0 {
		t.Fatalf("denied request must not reach the plugin ingress, got %d hits", *ingressHits)
	}
}

func TestHandleDynamicRoute_DenyWithPluginStatus(t *testing.T) {
	p, _, stop := startSniffPlugin(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Connector-Deny-Status", strconv.Itoa(http.StatusTooManyRequests))
		w.WriteHeader(int(connector_plugin.ControlStatusCode_DENY))
	})
	defer stop()

	rec := httptest.NewRecorder()
	p.HandleDynamicRoute(rec, httptest.NewRequest("GET", "http://example.com/", nil), "203.0.113.5")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected plugin-chosen 429, got %d", rec.Code)
	}
}

func TestHandleDynamicRoute_DenyIgnoresNonErrorStatus(t *testing.T) {
	p, _, stop := startSniffPlugin(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Connector-Deny-Status", "200")
		w.WriteHeader(int(connector_plugin.ControlStatusCode_DENY))
	})
	defer stop()

	rec := httptest.NewRecorder()
	p.HandleDynamicRoute(rec, httptest.NewRequest("GET", "http://example.com/", nil), "203.0.113.5")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a deny must never turn into a success status, got %d", rec.Code)
	}
}

func TestHandleDynamicRoute_SkipStillFallsThrough(t *testing.T) {
	p, ingressHits, stop := startSniffPlugin(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotImplemented)
	})
	defer stop()

	rec := httptest.NewRecorder()
	if handled, denial := p.HandleDynamicRoute(rec, httptest.NewRequest("GET", "http://example.com/", nil), "203.0.113.5"); handled || denial != nil {
		t.Fatal("skip must not count as handled")
	}
	if *ingressHits != 0 {
		t.Fatal("skipped request must not reach the plugin ingress")
	}
}

func TestSniffHandler_DenyHelperSetsHeaders(t *testing.T) {
	mux := http.NewServeMux()
	pr := connector_plugin.NewPathRouter()
	pr.RegisterDynamicSniffHandler("/sniff", mux, func(dsfr *connector_plugin.DynamicSniffForwardRequest) connector_plugin.SniffResult {
		return dsfr.Deny(http.StatusNotAcceptable, "test rule 1")
	})

	payload := connector_plugin.EncodeForwardRequestPayload(httptest.NewRequest("GET", "http://example.com/x", nil), "203.0.113.5")
	body, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/sniff/", bytes.NewReader(body)))

	if rec.Code != int(connector_plugin.ControlStatusCode_DENY) {
		t.Fatalf("expected %d, got %d", connector_plugin.ControlStatusCode_DENY, rec.Code)
	}
	if rec.Header().Get("X-Connector-Deny-Status") != "406" || rec.Header().Get("X-Connector-Deny-Reason") != "test rule 1" {
		t.Fatalf("unexpected deny headers: %v", rec.Header())
	}
}

func TestHandleDynamicRoute_DenyReportsSanitisedReason(t *testing.T) {
	p, _, stop := startSniffPlugin(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Connector-Deny-Status", "429")
		w.Header().Set("X-Connector-Deny-Reason", "WAF: SQL injection (942100)")
		w.WriteHeader(int(connector_plugin.ControlStatusCode_DENY))
	})
	defer stop()

	_, denial := p.HandleDynamicRoute(httptest.NewRecorder(), httptest.NewRequest("GET", "http://example.com/", nil), "203.0.113.5")
	if denial == nil || denial.Status != http.StatusTooManyRequests || denial.Reason != "WAF-SQL-injection-942100" || denial.Plugin == "" || denial.Plugin != sanitizeDenyReason(p.Spec.ID) {
		t.Fatalf("unexpected denial %+v", denial)
	}
}

func TestSanitizeDenyReason(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"crowdsec-ban":           "crowdsec-ban",
		"line1\r\nline2 [x]":     "line1-line2-x",
		"  spaced  ":             "spaced",
		"\u00fcml\u00e4ut":       "ml-ut",
		strings.Repeat("a", 100): strings.Repeat("a", maxDenyReasonLen),
	} {
		if got := sanitizeDenyReason(in); got != want {
			t.Errorf("sanitizeDenyReason(%q) = %q, want %q", in, got, want)
		}
	}
}

// A plugin that does not answer in time may be one that blocks requests, so the
// request must be rejected instead of being forwarded unchecked
func TestHandleDynamicRoute_SniffTimeout(t *testing.T) {
	previous := sniffClient
	sniffClient = &http.Client{Timeout: 50 * time.Millisecond}
	defer func() { sniffClient = previous }()

	release := make(chan struct{})
	p, ingressHits, stop := startSniffPlugin(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer stop()
	defer close(release)

	rec := httptest.NewRecorder()
	handled, denial := p.HandleDynamicRoute(rec, httptest.NewRequest("GET", "http://example.com/", nil), "203.0.113.5")
	if !handled || denial == nil || denial.Reason != "sniff-timeout" {
		t.Fatalf("expected a logged denial, got handled=%v denial=%+v", handled, denial)
	}
	if rec.Code != http.StatusGatewayTimeout || *ingressHits != 0 {
		t.Fatalf("expected 504 without reaching the ingress, got %d and %d hits", rec.Code, *ingressHits)
	}
}

// Plugins that are not running keep being skipped
func TestHandleDynamicRoute_PluginDown(t *testing.T) {
	p, _, stop := startSniffPlugin(t, func(http.ResponseWriter, *http.Request) {})
	stop()
	handled, denial := p.HandleDynamicRoute(httptest.NewRecorder(), httptest.NewRequest("GET", "http://example.com/", nil), "203.0.113.5")
	if handled || denial != nil {
		t.Fatalf("expected the request to pass, got handled=%v denial=%+v", handled, denial)
	}
}
