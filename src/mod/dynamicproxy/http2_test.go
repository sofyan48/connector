package dynamicproxy

import (
	"crypto/tls"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// The options must reach the client in the SETTINGS frame, the first frame a server sends
func TestConfigureHTTP2(t *testing.T) {
	router := &Router{Option: &RouterOption{
		H2MaxConcurrentStreams:         7,
		H2MaxUploadBufferPerConnection: 8 << 20,
		H2MaxUploadBufferPerStream:     5 << 20,
	}}

	//Only used for its certificate
	certSource := httptest.NewTLSServer(http.NotFoundHandler())
	defer certSource.Close()

	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	tlsConfig := &tls.Config{Certificates: certSource.TLS.Certificates}
	srv := &http.Server{Handler: http.NotFoundHandler(), TLSConfig: tlsConfig}
	if err := router.configureHTTP2(srv); err != nil {
		t.Fatal(err)
	}
	go srv.ServeTLS(server.Listener, "", "")
	defer srv.Close()

	conn, err := tls.Dial("tcp", server.Listener.Addr().String(), &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if proto := conn.ConnectionState().NegotiatedProtocol; proto != "h2" {
		t.Fatalf("negotiated %q instead of h2", proto)
	}
	//newMTLSConfigForClient clones this config, so it needs h2 as well
	if !slices.Contains(tlsConfig.NextProtos, "h2") {
		t.Errorf("h2 missing in the TLS config of the server: %v", tlsConfig.NextProtos)
	}

	//Client preface, followed by an empty SETTINGS frame
	io.WriteString(conn, "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n\x00\x00\x00\x04\x00\x00\x00\x00\x00")
	readFrame := func() (byte, []byte) {
		header := make([]byte, 9)
		if _, err := io.ReadFull(conn, header); err != nil {
			t.Fatal(err)
		}
		payload := make([]byte, int(header[0])<<16|int(header[1])<<8|int(header[2]))
		if _, err := io.ReadFull(conn, payload); err != nil {
			t.Fatal(err)
		}
		return header[3], payload
	}

	frameType, payload := readFrame()
	if frameType != 0x4 {
		t.Fatalf("first frame has type %d instead of SETTINGS", frameType)
	}
	settings := map[uint16]uint32{}
	for ; len(payload) >= 6; payload = payload[6:] {
		settings[binary.BigEndian.Uint16(payload)] = binary.BigEndian.Uint32(payload[2:])
	}
	if settings[0x3] != 7 {
		t.Errorf("max concurrent streams is %d", settings[0x3])
	}
	if settings[0x4] != 5<<20 {
		t.Errorf("stream window is %d", settings[0x4])
	}

	//The connection window is raised from the initial 65535 bytes with a WINDOW_UPDATE frame
	for {
		frameType, payload = readFrame()
		if frameType == 0x8 {
			break
		}
	}
	if window := binary.BigEndian.Uint32(payload) + 65535; window != 8<<20 {
		t.Errorf("connection window is %d", window)
	}
}
