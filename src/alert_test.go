package main

import (
	"net/http/httptest"
	"testing"
)

func TestManagementClientIP(t *testing.T) {
	for _, test := range []struct{ remote, forwarded, want string }{
		{"192.0.2.1:1000", "", "192.0.2.1"},
		{"192.0.2.1:1000", "10.0.0.1", "192.0.2.1"}, //Forged, the client is not a proxy
		{"127.0.0.1:1000", "", "127.0.0.1"},
		{"127.0.0.1:1000", "192.0.2.1", "192.0.2.1"},
		{"127.0.0.1:1000", "10.0.0.1, 192.0.2.1", "192.0.2.1"}, //The client sent the first one
		{"[::1]:1000", "invalid", "::1"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = test.remote
		r.Header.Set("X-Forwarded-For", test.forwarded)
		r.Header.Set("X-Real-Ip", "10.9.9.9")
		if got := managementClientIP(r); got != test.want {
			t.Errorf("%+v: got %s", test, got)
		}
	}
}
