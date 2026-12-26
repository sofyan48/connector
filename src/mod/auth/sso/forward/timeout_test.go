package forward

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/info/logger"
)

func newTestRouter(t *testing.T, address string, timeout time.Duration) *AuthRouter {
	t.Helper()
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	return &AuthRouter{
		client:  &http.Client{Timeout: timeout},
		options: &AuthRouterOptions{Address: address, Logger: log},
	}
}

// A hanging Authz Server must neither hold requests forever nor let them pass
func TestAuthzServerHangs(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)

	check := func(name string, router *AuthRouter, r *http.Request) {
		start := time.Now()
		w := httptest.NewRecorder()
		if err := router.HandleAuthProviderRouting(w, r); err == nil || w.Code != http.StatusInternalServerError {
			t.Errorf("%s: request was let through, status %d, error %v", name, w.Code, err)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("%s: took %v", name, elapsed)
		}
	}

	r := httptest.NewRequest("GET", "http://app.example.com/", nil)
	check("timeout", newTestRouter(t, srv.URL, 50*time.Millisecond), r)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	check("client gone", newTestRouter(t, srv.URL, time.Minute), r.WithContext(ctx))
}
