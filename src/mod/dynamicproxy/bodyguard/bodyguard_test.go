package bodyguard

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const pause = 300 * time.Millisecond

// newServer runs handler behind a Guard with short timeouts
func newServer(t *testing.T, handler func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()
	before := []time.Duration{Timeout, StreamTimeout, drainTimeout, probeTimeout}
	Timeout, StreamTimeout, drainTimeout, probeTimeout = pause, pause, pause, pause/3
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, finish := Watch(w, r)
		defer finish()
		handler(w, r)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(func() {
		server.CloseClientConnections()
		server.Close()
		Timeout, StreamTimeout, drainTimeout, probeTimeout = before[0], before[1], before[2], before[3]
	})
	return server
}

// open sends the start of a request over HTTP/1.1 and keeps the connection open
func open(t *testing.T, server *httptest.Server, header string, body string) (net.Conn, *bufio.Reader) {
	t.Helper()
	conn, err := tls.Dial("tcp", server.Listener.Addr().String(), &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(20 * pause))
	fmt.Fprintf(conn, "POST / HTTP/1.1\r\nHost: a.test\r\n%s\r\n\r\n%s", header, body)
	return conn, bufio.NewReader(conn)
}

// A client that stops sending must not keep the request open, whatever the handler does
func TestStalledClient(t *testing.T) {
	large := strings.Repeat("x", 100000)
	handlers := map[string]func(http.ResponseWriter, *http.Request){
		"reads the body":                 func(w http.ResponseWriter, r *http.Request) { io.Copy(io.Discard, r.Body) },
		"answers at once":                func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) },
		"answers at once, long response": func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, large) },
		"closes the body":                func(w http.ResponseWriter, r *http.Request) { r.Body.Close() },
	}
	for name, handler := range handlers {
		for _, body := range []string{"Content-Length: 100000", "Content-Length: 10000000", "Transfer-Encoding: chunked"} {
			t.Run(name+" "+body, func(t *testing.T) {
				done := make(chan struct{})
				server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
					defer close(done)
					handler(w, r)
				})
				_, reader := open(t, server, body, "5\r\nhello\r\n")
				select {
				case <-done:
				case <-time.After(15 * pause):
					t.Fatal("the handler still runs")
				}
				//The server closes the connection, so there is no goroutine left
				if _, err := io.Copy(io.Discard, reader); err != nil && strings.Contains(err.Error(), "timeout") {
					t.Fatal("the connection is still open")
				}
			})
		}
	}
}

func TestStalledIsReported(t *testing.T) {
	stalled := make(chan bool, 1)
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		stalled <- err != nil && From(r.Context()).Stalled()
	})
	open(t, server, "Content-Length: 100", "hello")
	if !<-stalled {
		t.Error("not reported over HTTP/1.1")
	}
	reader, writer := io.Pipe()
	defer writer.Close()
	go writer.Write([]byte("hello"))
	r, _ := http.NewRequest("POST", server.URL, reader)
	go server.Client().Do(r)
	if !<-stalled {
		t.Error("not reported over HTTP/2")
	}
}

// slowReader returns one byte at a time
type slowReader struct{ left int }

func (s *slowReader) Read(p []byte) (int, error) {
	if s.left == 0 {
		return 0, io.EOF
	}
	s.left--
	time.Sleep(pause / 4)
	p[0] = 'x'
	return 1, nil
}

// Requests that take longer than the timeout for another reason must not be stopped
func TestSlowRequests(t *testing.T) {
	handlers := map[string]func(http.ResponseWriter, *http.Request){
		//Like an upstream that does not accept more data yet
		"handler waits before reading": func(w http.ResponseWriter, r *http.Request) { time.Sleep(4 * pause) },
		"handler works after reading": func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, io.LimitReader(r.Body, 12))
			io.Copy(io.Discard, r.Body)
			select {
			case <-time.After(4 * pause):
			case <-r.Context().Done():
				panic("the request was canceled")
			}
		},
	}
	for name, handler := range handlers {
		for _, http2 := range []bool{false, true} {
			for _, size := range []int64{12, -1} {
				t.Run(fmt.Sprint(name, " HTTP/2 ", http2, " length ", size), func(t *testing.T) {
					server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
						handler(w, r)
						rest, err := io.ReadAll(r.Body)
						fmt.Fprint(w, len(rest), err, r.ProtoMajor)
					})
					client := server.Client()
					if !http2 {
						client = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
						defer client.CloseIdleConnections()
					}
					r, _ := http.NewRequest("POST", server.URL, &slowReader{left: 12})
					r.ContentLength = size
					res, err := client.Do(r)
					if err != nil {
						t.Fatal(err)
					}
					defer res.Body.Close()
					got, _ := io.ReadAll(res.Body)
					want := "12 <nil> "
					if strings.Contains(name, "after") {
						want = "0 <nil> "
					}
					if want += fmt.Sprint(res.ProtoMajor); string(got) != want || (res.ProtoMajor == 2) != http2 {
						t.Errorf("got %q, want %q", got, want)
					}
				})
			}
		}
	}
}

// Calls that stay open without messages are normal for gRPC, and in both directions after the response
func TestOpenStreams(t *testing.T) {
	for _, contentType := range []string{"application/grpc", "text/plain"} {
		t.Run(contentType, func(t *testing.T) {
			server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
				From(r.Context()).Answered()
				body, err := io.ReadAll(r.Body)
				fmt.Fprint(w, string(body), err)
			})
			reader, writer := io.Pipe()
			r, _ := http.NewRequest("POST", server.URL, reader)
			r.Header.Set("Content-Type", contentType)
			res, err := server.Client().Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			time.Sleep(4 * pause)
			io.WriteString(writer, "late")
			writer.Close()
			if got, _ := io.ReadAll(res.Body); string(got) != "late<nil>" {
				t.Errorf("got %q", got)
			}
		})
	}
}

// The deadline for the rest of a body must not affect later requests of the connection
func TestConnectionIsUsedAgain(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Slow") != "" {
			select {
			case <-time.After(3 * pause):
			case <-r.Context().Done():
				return
			}
		}
		io.WriteString(w, "ok")
	})
	conn, reader := open(t, server, "Content-Length: 5", "hello")
	for range 2 {
		res, err := http.ReadResponse(reader, nil)
		if err != nil {
			t.Fatal(err)
		}
		if body, _ := io.ReadAll(res.Body); string(body) != "ok" {
			t.Fatalf("got %q", body)
		}
		time.Sleep(2 * pause)
		fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: a.test\r\nSlow: 1\r\n\r\n")
	}
}

func TestNoGuard(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	watched, finish := Watch(httptest.NewRecorder(), r)
	finish()
	if watched != r {
		t.Error("a request without body does not need a guard")
	}
	var g *Guard = From(context.Background())
	g.Answered()
	if g.Stalled() {
		t.Error("a nil guard is stalled")
	}
}
