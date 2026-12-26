package dpcore

import (
	"container/list"
	"crypto/tls"
	"net/http"
	"sync"
	"time"
)

/*
	Transport.go

	Some requests cannot use the shared transport of an upstream as it is: they
	need HTTP/1.1, or a TLS SNI taken from the request host. A transport owns its
	connection pool, so creating one per request opens a new upstream connection
	every time and leaves the old one idle until IdleConnTimeout. The variants
	are therefore kept and reused.
*/

// defaultResponseHeaderTimeout is used by upstreams without their own setting.
// Change it with SetDefaultResponseHeaderTimeout before any proxy is created
var defaultResponseHeaderTimeout = 300 * time.Second

// SetDefaultResponseHeaderTimeout sets how long to wait for the response headers
// of upstreams that have no timeout configured, 0 waits forever. Not safe for
// concurrent use, call it once at startup
func SetDefaultResponseHeaderTimeout(timeout time.Duration) {
	defaultResponseHeaderTimeout = max(timeout, 0)
}

// maxTransportVariants bounds the variants kept per upstream. The SNI comes from
// the request, so a wildcard host or the default site can see any number of names
const maxTransportVariants = 64

type transportKey struct {
	base       *http.Transport
	serverName string //SNI override, empty to keep the one of the base transport
	http11     bool
}

type transportVariant struct {
	key       transportKey
	transport *http.Transport
}

// transportCache holds the most recently used transport variants.
// The zero value is ready to use
type transportCache struct {
	mutex   sync.Mutex
	entries map[transportKey]*list.Element
	order   *list.List //Most recently used first
}

// get returns the variant for the given key, creating it on first use
func (c *transportCache) get(key transportKey) *http.Transport {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if element, ok := c.entries[key]; ok {
		c.order.MoveToFront(element)
		return element.Value.(*transportVariant).transport
	}
	if c.entries == nil {
		c.entries = map[transportKey]*list.Element{}
		c.order = list.New()
	}

	variant := &transportVariant{key: key, transport: newTransportVariant(key)}
	c.entries[key] = c.order.PushFront(variant)
	if c.order.Len() > maxTransportVariants {
		oldest := c.order.Remove(c.order.Back()).(*transportVariant)
		delete(c.entries, oldest.key)
		//Requests in flight are not affected
		oldest.transport.CloseIdleConnections()
	}
	return variant.transport
}

func newTransportVariant(key transportKey) *http.Transport {
	transport := key.base.Clone()
	if transport.TLSClientConfig == nil {
		transport.TLSClientConfig = &tls.Config{}
	}
	if key.http11 {
		// Disable HTTP/2 by setting TLSNextProto to a non-nil empty map. The base
		// transport may already have added h2 to the ALPN list, so reset it too
		transport.TLSNextProto = make(map[string]func(authority string, c *tls.Conn) http.RoundTripper)
		transport.ForceAttemptHTTP2 = false
		transport.TLSClientConfig.NextProtos = []string{"http/1.1"}
	}
	if key.serverName != "" {
		transport.TLSClientConfig.ServerName = key.serverName
	}
	return transport
}
