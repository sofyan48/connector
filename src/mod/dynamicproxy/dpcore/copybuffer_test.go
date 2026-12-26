package dpcore

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"
)

func newCopyTestProxy(t testing.TB) *httptest.Server {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		size, _ := strconv.Atoi(r.URL.Query().Get("size"))
		body := bytes.Repeat([]byte(r.URL.Query().Get("fill")), size)
		if r.URL.Query().Get("length") != "" {
			w.Header().Set("Content-Length", strconv.Itoa(size))
		}
		w.Write(body)
	}))
	t.Cleanup(upstream.Close)
	target, _ := url.Parse(upstream.URL)
	core := NewDynamicProxyCore(target, "", &DpcoreOptions{FlushInterval: 100 * time.Millisecond})
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		core.ServeHTTP(w, r, &ResponseRewriteRuleSet{ProxyDomain: target.Host, OriginalHost: r.Host})
	}))
	t.Cleanup(proxy.Close)
	return proxy
}

// The copy buffers are shared, a response must never contain data of another one
func TestConcurrentResponsesKeepTheirBody(t *testing.T) {
	proxy := newCopyTestProxy(t)
	var clients sync.WaitGroup
	for c := range 16 {
		clients.Go(func() {
			fill := string(rune('a' + c))
			for i := range 30 {
				size := []int{0, 1, 1024, 64 * 1024, 64*1024 + 1, 300_000}[(c+i)%6]
				length := []string{"", "&length=1"}[i%2] //Chunked responses are flushed at once
				res, err := http.Get(fmt.Sprintf("%s/?fill=%s&size=%d%s", proxy.URL, fill, size, length))
				if err != nil {
					t.Error(err)
					return
				}
				body, err := io.ReadAll(res.Body)
				res.Body.Close()
				if err != nil || !bytes.Equal(body, bytes.Repeat([]byte(fill), size)) {
					t.Errorf("client %s: wrong body, %d of %d bytes: %v", fill, len(body), size, err)
				}
			}
		})
	}
	clients.Wait()
}

type discardResponse struct{ header http.Header }

func (d discardResponse) Header() http.Header         { return d.header }
func (d discardResponse) Write(p []byte) (int, error) { return len(p), nil }
func (d discardResponse) WriteHeader(int)             {}
func (d discardResponse) Flush()                      {}

func BenchmarkCopyResponse(b *testing.B) {
	p := &ReverseProxy{}
	body := make([]byte, 1024)
	b.ReportAllocs()
	for b.Loop() {
		p.copyResponse(discardResponse{}, bytes.NewReader(body), 0)
	}
}
