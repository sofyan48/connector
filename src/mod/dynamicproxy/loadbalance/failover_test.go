package loadbalance

import (
	"slices"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/info/logger"
)

func TestUnreachableUpstreams(t *testing.T) {
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	m := NewLoadBalancer(&Options{Logger: log})
	defer m.Close()
	a, b, c := &Upstream{OriginIpOrDomain: "a"}, &Upstream{OriginIpOrDomain: "b"}, &Upstream{OriginIpOrDomain: "c"}
	all := []*Upstream{a, b, c}
	check := func(step string, got []*Upstream, want ...*Upstream) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %s, want %s", step, GetUpstreamsAsString(got), GetUpstreamsAsString(want))
		}
	}

	a.MarkUnreachable()
	check("one is unreachable", m.FilterOfflineOrigins(all, 3, false), b, c)
	check("automatic fallback is disabled", m.FilterOfflineOrigins(all, 3, true), a, b, c)
	m.NotifyHostOnlineState("http://c", false)
	check("another one is offline", m.FilterOfflineOrigins(all, 3, false), b)
	b.MarkUnreachable()
	check("no other is left", m.FilterOfflineOrigins(all, 3, false), a, b)
	a.unreachableUntil.Store(time.Now().Add(-time.Second).UnixNano())
	check("time is over", m.FilterOfflineOrigins(all, 3, false), a)

	check("failover", m.FailoverOrigins(all, []*Upstream{a}, false), b)
	check("failover without others", m.FailoverOrigins(all, []*Upstream{a, b}, false))
	check("failover is disabled", m.FailoverOrigins(all, []*Upstream{a}, true))
}
