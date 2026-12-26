package modh2c

/*
	modh2c.go

	This module is a simple h2c roundtripper for dpcore
*/

import (
	"context"
	"net/http"
	"time"
)

type H2CRoundTripper struct {
}

func NewH2CRoundTripper() *H2CRoundTripper {
	return &H2CRoundTripper{}
}

// newH2CTransport returns a transport that only speaks HTTP/2 over cleartext TCP
func newH2CTransport() *http.Transport {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	return &http.Transport{Protocols: protocols}
}

// Example from https://github.com/thrawn01/h2c-golang-example/blob/master/cmd/client/main.go
func (h2c *H2CRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second*10)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, req.Method, req.URL.String(), req.Body)
	if err != nil {
		return nil, err
	}

	// Copy headers
	req.Header = req.Header.Clone()

	tr := newH2CTransport()

	return tr.RoundTrip(req)
}

func (h2c *H2CRoundTripper) CheckServerSupportsH2C(serverURL string) bool {
	req, err := http.NewRequest("GET", serverURL, nil)
	if err != nil {
		return false
	}

	tr := newH2CTransport()
	_, err = tr.RoundTrip(req)
	return err == nil
}
