package forward

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequestBodyLimit(t *testing.T) {
	asked, received := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked, received = asked+1, len(body)
	}))
	defer srv.Close()
	router := newTestRouter(t, srv.URL, 10*time.Second)
	router.options.RequestIncludeBody = true

	for _, tc := range []struct {
		name        string
		size        int
		knownLength bool
		allowed     bool
	}{
		{"small", 100, true, true},
		{"at the limit", maxRequestBodySize, true, true},
		{"at the limit, unknown length", maxRequestBodySize, false, true},
		{"over the limit", maxRequestBodySize + 1, true, false},
		{"over the limit, unknown length", maxRequestBodySize + 1, false, false},
	} {
		asked, received = 0, 0
		r := httptest.NewRequest("POST", "http://app.example.com/", bytes.NewReader(make([]byte, tc.size)))
		if !tc.knownLength {
			r.ContentLength = -1
		}
		w := httptest.NewRecorder()
		err := router.HandleAuthProviderRouting(w, r)

		if !tc.allowed {
			if err == nil || w.Code != http.StatusRequestEntityTooLarge || asked != 0 {
				t.Errorf("%s: got status %d, error %v, authz requests %d", tc.name, w.Code, err, asked)
			}
			continue
		}
		if err != nil || received != tc.size {
			t.Errorf("%s: authz server received %d of %d bytes, error %v", tc.name, received, tc.size, err)
		}
		//The upstream still needs the whole body
		if rest, _ := io.ReadAll(r.Body); len(rest) != tc.size {
			t.Errorf("%s: %d of %d bytes left for the upstream", tc.name, len(rest), tc.size)
		}
	}
}
