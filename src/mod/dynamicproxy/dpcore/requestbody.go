package dpcore

import (
	"io"
	"net/http"
)

// sizedBody ends after the announced length, without another read of the original body
type sizedBody struct {
	io.ReadCloser
	remaining int64
}

func (b *sizedBody) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.ReadCloser.Read(p)
	b.remaining -= int64(n)
	return n, err
}

// limitBody stops the transport from reading the request body after its announced length. The
// transport does so to find surplus data. If the upstream has answered by then, the server has
// closed the body already, and the transport drops the connection because of the failed read.
// The client then got only a part of the response
func limitBody(r *http.Request) {
	if r.Body != nil && r.Body != http.NoBody && r.ContentLength > 0 {
		r.Body = &sizedBody{ReadCloser: r.Body, remaining: r.ContentLength}
	}
}
