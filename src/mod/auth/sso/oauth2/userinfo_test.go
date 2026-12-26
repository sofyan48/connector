package oauth2

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestCheckUserInfo(t *testing.T) {
	previous := providerClient
	providerClient = &http.Client{Timeout: 100 * time.Millisecond}
	defer func() { providerClient = previous }()

	release := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	})
	mux.HandleFunc("/denied", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	mux.HandleFunc("/hang", func(http.ResponseWriter, *http.Request) { <-release })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	defer close(release)

	for _, tc := range []struct {
		url string
		ok  bool
	}{
		{srv.URL + "/ok", true},
		{srv.URL + "/denied", false},
		{srv.URL + "/hang", false},
		{"http://127.0.0.1:1/", false}, //Unreachable, this used to panic
	} {
		router := &OAuth2Router{options: &OAuth2RouterOptions{OAuth2UserInfoUrl: tc.url}}
		start := time.Now()
		err := router.checkUserInfo(context.Background(), &oauth2.Config{}, "token")
		if (err == nil) != tc.ok {
			t.Errorf("%s: got error %v", tc.url, err)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("%s: took %v", tc.url, elapsed)
		}
	}
}
