package dpcore

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// closedBody fails like the body of a request that was answered already
type closedBody struct {
	io.Reader
	t         *testing.T
	remaining int
}

func (b *closedBody) Read(p []byte) (int, error) {
	if b.remaining == 0 {
		b.t.Error("body read after its announced length")
		return 0, http.ErrBodyReadAfterClose
	}
	n, err := b.Reader.Read(p)
	b.remaining -= n
	return n, err
}

func (b *closedBody) Close() error { return nil }

func TestRequestBodyIsNotReadAfterItsLength(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Write(body)
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := NewDynamicProxyCore(target, "", &DpcoreOptions{})

	for _, size := range []int{1, 1000, 100000} {
		body := strings.Repeat("a", size)
		r := httptest.NewRequest("POST", "/", nil)
		r.Body = &closedBody{Reader: strings.NewReader(body), t: t, remaining: size}
		r.ContentLength = int64(size)
		w := httptest.NewRecorder()
		if _, err := proxy.ServeHTTP(w, r, &ResponseRewriteRuleSet{ProxyDomain: target.Host, OriginalHost: r.Host}); err != nil {
			t.Fatal(err)
		}
		if w.Body.String() != body {
			t.Errorf("%d bytes sent, %d returned", size, w.Body.Len())
		}
	}
}
