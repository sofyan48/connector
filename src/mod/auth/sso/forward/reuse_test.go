package forward

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A new connection for most requests would make each of them wait for another handshake
func TestAuthzConnectionsAreReused(t *testing.T) {
	var opened atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(5 * time.Millisecond) //Lets the requests overlap
		w.Write([]byte(strings.Repeat("ok", 4000)))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	router := newTestRouter(t, srv.URL, time.Minute)
	router.client.Transport = newAuthzTransport()
	defer router.client.CloseIdleConnections()

	const clients, rounds = 20, 10
	for range rounds {
		var group sync.WaitGroup
		for range clients {
			group.Go(func() {
				r := httptest.NewRequest("GET", "http://app.example.com/", nil)
				if err := router.HandleAuthProviderRouting(httptest.NewRecorder(), r); err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
	}
	if count := opened.Load(); count > 2*clients {
		t.Errorf("%d connections for %d requests of %d clients", count, clients*rounds, clients)
	}
}
