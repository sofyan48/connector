// Package bodyguard ends requests whose client stopped sending the body. Without it, such a
// request stays open for as long as the client wants, with its goroutines and connections.
//
// Only a client that sends nothing at all is stopped, a slow upload can take any time.
package bodyguard

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ErrStalled is the reason a request was ended
var ErrStalled = errors.New("the client stopped sending the request body")

// How long a client can pause. Variables only for the tests
var (
	//Timeout is for a body of known length, such as a file
	Timeout = time.Minute

	//StreamTimeout is for a body of unknown length, which can be made while it is sent
	StreamTimeout = 5 * time.Minute

	//drainTimeout is how long the server waits for the rest of a body that nobody reads
	drainTimeout = 10 * time.Second

	//probeTimeout is how long to wait for a body that is not in use
	probeTimeout = time.Second
)

type contextKey struct{}

// Guard watches the body of one request. A nil Guard does nothing
type Guard struct {
	body            io.ReadCloser
	setReadDeadline func(time.Time) error
	timeout         time.Duration
	http1           bool

	mutex    sync.Mutex
	timer    *time.Timer
	progress time.Time //Last time a read started or ended
	reading  int       //Reads that wait for the client
	ended    bool      //The body was read to its end, failed or was closed
	stopped  bool
	stalled  bool
}

// Watch returns the request to use from there on. finish has to be called when it was handled
func Watch(w http.ResponseWriter, r *http.Request) (watched *http.Request, finish func()) {
	if r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0 || From(r.Context()) != nil {
		return r, func() {}
	}
	http1 := r.ProtoMajor < 2
	if !http1 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
		//A call can stay open without messages
		return r, func() {}
	}
	g := &Guard{body: r.Body, setReadDeadline: http.NewResponseController(w).SetReadDeadline, timeout: Timeout, http1: http1, progress: time.Now()}
	if r.ContentLength < 0 {
		g.timeout = StreamTimeout
	}
	//Locked, as the timer can fire before it is stored
	g.mutex.Lock()
	g.timer = time.AfterFunc(g.timeout, g.check)
	g.mutex.Unlock()

	//A copy, the server still needs its own body
	r = r.WithContext(context.WithValue(r.Context(), contextKey{}, g))
	r.Body = g
	return r, g.finish
}

// From returns the Guard of a request by its context, or nil
func From(ctx context.Context) *Guard {
	g, _ := ctx.Value(contextKey{}).(*Guard)
	return g
}

func (g *Guard) Read(p []byte) (int, error) {
	g.begin()
	n, err := g.body.Read(p)
	g.end(err != nil)
	return n, err
}

// Close can wait for the client too, as the server reads the rest of a short body
func (g *Guard) Close() error {
	g.begin()
	err := g.body.Close()
	g.end(true)
	return err
}

func (g *Guard) begin() {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.reading++
	g.progress = time.Now()
}

func (g *Guard) end(bodyEnded bool) {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.reading--
	g.progress = time.Now()
	if bodyEnded {
		g.ended = true
		g.stop()
	}
}

// stop ends the checks, the mutex must be held
func (g *Guard) stop() {
	g.stopped = true
	g.timer.Stop()
}

// check is called by the timer
func (g *Guard) check() {
	g.mutex.Lock()
	if g.stopped {
		g.mutex.Unlock()
		return
	}
	if idle := time.Since(g.progress); idle < g.timeout {
		g.timer.Reset(g.timeout - idle)
		g.mutex.Unlock()
		return
	}
	waiting := g.reading > 0
	g.mutex.Unlock()

	if !waiting && g.http1 {
		//The server itself reads the rest of the body before it sends a response, which is not seen here
		ended := false
		waiting, ended = g.probe()
		if ended {
			g.mutex.Lock()
			g.ended = true
			g.stop()
			g.mutex.Unlock()
			return
		}
	}

	g.mutex.Lock()
	defer g.mutex.Unlock()
	if g.stopped {
		return
	}
	if !waiting || time.Since(g.progress) < g.timeout {
		//An upstream that is slow to read is not the fault of the client
		g.timer.Reset(g.timeout)
		return
	}
	g.stalled = true
	g.stop()
	g.setReadDeadline(time.Now())
}

// probe tells if something waits for the body, which keeps it locked, and if it was read to its end
func (g *Guard) probe() (waiting bool, ended bool) {
	result := make(chan error, 1)
	go func() {
		_, err := g.body.Read(nil)
		result <- err
	}()
	select {
	case err := <-result:
		return false, err != nil
	case <-time.After(probeTimeout):
		return true, false
	}
}

// Answered has to be called when the upstream sent its response. With HTTP/2 and later both
// sides can send at the same time from there on, and the client can pause
func (g *Guard) Answered() {
	if g == nil || g.http1 {
		return
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.stop()
}

// Stalled returns true if the request was ended because of its client
func (g *Guard) Stalled() bool {
	if g == nil {
		return false
	}
	g.mutex.Lock()
	defer g.mutex.Unlock()
	return g.stalled
}

func (g *Guard) finish() {
	g.mutex.Lock()
	defer g.mutex.Unlock()
	g.stop()
	if !g.ended && !g.stalled && g.http1 {
		//The server reads the rest before the next request, for which it sets another deadline
		g.setReadDeadline(time.Now().Add(drainTimeout))
	}
}
