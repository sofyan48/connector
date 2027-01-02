package dynamicproxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptrace"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
)

/*
	failover.go

	Sends a request to another upstream of the host if no connection to the picked one can
	be made. The request was not sent at that point, so this is safe for every method. Once
	there is a connection the request is never repeated, as the upstream may have acted on it.
*/

// failoverConnectTimeout is how long to wait for a connection while there is another upstream
// to try. It is the timeout of the uptime monitor. A variable only for the tests
var failoverConnectTimeout = 5 * time.Second

// forwardWithFailover calls forward with the picked upstream, and again with another one for
// as long as attempt.failover returned true
func (router *Router) forwardWithFailover(w http.ResponseWriter, r *http.Request, target *ProxyEndpoint, upstream *loadbalance.Upstream, forward func(*loadbalance.Upstream, *upstreamAttempt)) {
	tried := []*loadbalance.Upstream{}
	var body *unsentBody
	for {
		tried = append(tried, upstream)
		others := router.loadBalancer.FailoverOrigins(target.ActiveOrigins, tried, target.DisableAutoFallback)
		if len(others) == 0 {
			//Nothing to fail over to, the attempt does not have to be watched
			upstream.Use(func() { forward(upstream, nil) })
			return
		}

		if body == nil && r.Body != nil && r.Body != http.NoBody {
			body = &unsentBody{body: r.Body}
			defer body.finish()
			r.Body = body.next()
		}
		attempt := &upstreamAttempt{body: body}
		upstream.Use(func() { forward(upstream, attempt) })
		attempt.finish()
		if !attempt.failedOver() {
			return
		}

		if body != nil {
			r.Body = body.next()
		}
		upstream.MarkUnreachable()
		next, err := router.loadBalancer.PickFailover(w, r, others, target.LoadBalanceAlgorithm, target.UseStickySession)
		if err != nil {
			//They went offline in the meantime, still worth a try
			next = others[0]
		}
		router.Option.Logger.PrintAndLog("proxy", "Upstream "+upstream.OriginIpOrDomain+" of "+target.RootOrMatchingDomain+" cannot be reached, using "+next.OriginIpOrDomain+" instead", attempt.err)
		upstream = next
	}
}

// upstreamAttempt watches if a request gets a connection to its upstream. It is nil if there
// is no other upstream to try
type upstreamAttempt struct {
	body   *unsentBody //nil if the request has none
	client context.Context
	cancel context.CancelFunc
	err    error //Why the request has to go to another upstream

	mutex      sync.Mutex
	connecting bool //A connection was asked for, and there is none yet
	timer      *time.Timer
}

// request returns the request to send in this attempt
func (a *upstreamAttempt) request(r *http.Request) *http.Request {
	if a == nil {
		return r
	}
	a.client = r.Context()
	ctx, cancel := context.WithCancel(a.client)
	a.cancel = cancel
	trace := &httptrace.ClientTrace{
		GetConn: func(string) { a.setConnecting(true) },
		GotConn: func(httptrace.GotConnInfo) { a.setConnecting(false) },
	}
	if isWebSocketRequest(r) {
		//The WebSocket dialer reports the connection before its TLS handshake. Not for other
		//requests, which can use one connection while another one is still being made
		trace.TLSHandshakeStart = func() { a.setConnecting(true) }
		trace.TLSHandshakeDone = func(_ tls.ConnectionState, err error) {
			if err == nil {
				a.setConnecting(false)
			}
		}
	}
	return r.WithContext(httptrace.WithClientTrace(ctx, trace))
}

func (a *upstreamAttempt) setConnecting(connecting bool) {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	a.connecting = connecting
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	if connecting {
		a.timer = time.AfterFunc(failoverConnectTimeout, a.timeout)
	}
}

// timeout is called by the timer
func (a *upstreamAttempt) timeout() {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.connecting {
		a.cancel()
	}
}

// failover returns true if the request failed without being sent and goes to another upstream.
// Nothing may be written to the client then
func (a *upstreamAttempt) failover(err error) bool {
	if a == nil || a.client == nil || a.client.Err() != nil {
		return false
	}
	a.mutex.Lock()
	connecting := a.connecting
	a.mutex.Unlock()
	if !connecting || a.body != nil && !a.body.unsent() {
		return false
	}
	a.err = err
	return true
}

func (a *upstreamAttempt) failedOver() bool {
	return a != nil && a.err != nil
}

func (a *upstreamAttempt) finish() {
	if a.cancel == nil {
		return
	}
	a.cancel()
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if a.timer != nil {
		a.timer.Stop()
	}
}

// unsentBody is a request body that can be used for another attempt as long as nothing of it
// is lost. The transport closes the body even if it could not connect, which is held back
type unsentBody struct {
	body io.ReadCloser

	mutex   sync.Mutex
	head    []byte //First byte, which the proxy core reads to find out if a body of unknown length is empty
	reading int
	used    bool //More than the head was read
	last    bool //There is no other attempt
	closed  bool
}

// next returns the body for an attempt
func (b *unsentBody) next() io.ReadCloser {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(b.head), b), b}
}

func (b *unsentBody) unsent() bool {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return !b.used && b.reading == 0
}

func (b *unsentBody) Read(p []byte) (int, error) {
	b.mutex.Lock()
	b.reading++
	b.mutex.Unlock()
	n, err := b.body.Read(p)
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.reading--
	if n == 1 && b.head == nil {
		b.head = []byte{p[0]}
	} else if n > 0 {
		b.used = true
	}
	return n, err
}

func (b *unsentBody) Close() error {
	b.mutex.Lock()
	b.closed = true
	now := b.used || b.last
	b.mutex.Unlock()
	if !now {
		return nil
	}
	return b.body.Close()
}

// finish has to be called after the last attempt
func (b *unsentBody) finish() {
	b.mutex.Lock()
	b.last = true
	pending := b.closed && !b.used
	b.mutex.Unlock()
	if pending {
		b.body.Close()
	}
}
