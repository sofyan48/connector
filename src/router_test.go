package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The admin panel has its own login page, so its files must load without a session
func TestFSHandlerServesPanelWithoutLogin(t *testing.T) {
	files := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})

	recorder := httptest.NewRecorder()
	FSHandler(files).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/assets/index.js", nil))
	if recorder.Code != http.StatusTeapot {
		t.Errorf("asset: got status %d, want the file to be served", recorder.Code)
	}

	// The page itself is only there after "make web"
	recorder = httptest.NewRecorder()
	FSHandler(files).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	want := http.StatusOK
	if !adminPanelExists() {
		want = http.StatusServiceUnavailable
	}
	if recorder.Code != want {
		t.Errorf("/: got status %d, want %d", recorder.Code, want)
	}

	for _, path := range []string{"/index.html", "/login.html", "/reset.html"} {
		recorder = httptest.NewRecorder()
		FSHandler(files).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if location := recorder.Header().Get("Location"); location != "/" {
			t.Errorf("%s: got redirect to %q, want /", path, location)
		}
	}
}

func TestIsPublicFilePath(t *testing.T) {
	tests := map[string]bool{
		"/assets/index.js":         true,
		"/script/utils.js":         true,
		"/login.html":              false,
		"/":                        false,
		"/index.html":              false,
		"/assetsx":                 false,
		"/assets/../index.html":    false,
		"/script/../index.html":    false,
		"/img/public/../../x.html": false,
		"/components/status.html":  false,
	}
	for path, want := range tests {
		if got := isPublicFilePath(path); got != want {
			t.Errorf("isPublicFilePath(%q) = %v, want %v", path, got, want)
		}
	}
}
