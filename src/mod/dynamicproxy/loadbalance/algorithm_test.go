package loadbalance

import (
	"math/rand"
	"strings"
	"sync"
	"testing"

	"github.com/sofyan48/connector/mod/info/logger"
)

func newTestBalancer(t *testing.T) *RouteManager {
	t.Helper()
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	m := NewLoadBalancer(&Options{Logger: log})
	t.Cleanup(m.Close)
	return m
}

func TestRoundRobin(t *testing.T) {
	a, b, c := &Upstream{OriginIpOrDomain: "a"}, &Upstream{OriginIpOrDomain: "b"}, &Upstream{OriginIpOrDomain: "c"}
	for name, test := range map[string]struct {
		weights   [3]int
		upstreams []*Upstream
		want      string
	}{
		"same weight":        {[3]int{1, 1, 1}, []*Upstream{a, b, c}, "abcabc"},
		"different weight":   {[3]int{3, 1, 0}, []*Upstream{a, b, c}, "aabaaaba"},
		"fallback is unused": {[3]int{0, 1, 1}, []*Upstream{a, b, c}, "bcbc"},
		"only fallbacks":     {[3]int{0, 0, 0}, []*Upstream{a, b, c}, "abcabc"},
		"one upstream":       {[3]int{0, 0, 0}, []*Upstream{b}, "bb"},
	} {
		for _, algorithm := range []string{AlgorithmRoundRobin, AlgorithmLeastConnections} { //The same while nothing is in progress
			m := newTestBalancer(t)
			for i, upstream := range []*Upstream{a, b, c} {
				upstream.Weight, upstream.turn = test.weights[i], 0
			}
			got := ""
			for range test.want {
				picked, index, err := m.pickUpstream(test.upstreams, algorithm)
				if err != nil || test.upstreams[index] != picked {
					t.Fatalf("%s: index %d of %v, %v", name, index, picked, err)
				}
				got += picked.OriginIpOrDomain
			}
			if got != test.want {
				t.Errorf("%s, %s: got %s, want %s", name, algorithm, got, test.want)
			}
		}
	}
	if _, _, err := newTestBalancer(t).pickUpstream(nil, AlgorithmRoundRobin); err == nil {
		t.Error("no error without upstreams")
	}
}

func TestLeastConnections(t *testing.T) {
	m := newTestBalancer(t)
	a, b, c := &Upstream{OriginIpOrDomain: "a", Weight: 1}, &Upstream{OriginIpOrDomain: "b", Weight: 2}, &Upstream{OriginIpOrDomain: "c"}
	for _, test := range []struct {
		active [3]int64
		want   string
	}{
		{[3]int64{5, 4, 0}, "b"}, //c is a fallback
		{[3]int64{1, 3, 0}, "a"},
		{[3]int64{1, 1, 0}, "b"}, //For its weight
		{[3]int64{0, 1, 0}, "a"},
	} {
		a.active.Store(test.active[0])
		b.active.Store(test.active[1])
		c.active.Store(test.active[2])
		for range 3 {
			if picked, _, err := m.pickUpstream([]*Upstream{a, b, c}, AlgorithmLeastConnections); err != nil || picked.OriginIpOrDomain != test.want {
				t.Errorf("%v: got %v %v, want %s", test.active, picked, err, test.want)
			}
		}
	}
}

func TestConcurrentPicks(t *testing.T) {
	m := newTestBalancer(t)
	upstreams := []*Upstream{{OriginIpOrDomain: "a", Weight: 1}, {OriginIpOrDomain: "b", Weight: 1}, {OriginIpOrDomain: "c", Weight: 1}}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 500 {
				picked, _, err := m.pickUpstream(upstreams, []string{AlgorithmRoundRobin, AlgorithmLeastConnections}[rand.Intn(2)])
				if err != nil {
					t.Error(err)
					return
				}
				picked.Use(func() {})
			}
		})
	}
	wg.Wait()
	//Also counted down when the server aborts a request with a panic
	func() {
		defer func() { recover() }()
		upstreams[0].Use(func() { panic("abort") })
	}()
	sum := 0
	for _, upstream := range upstreams {
		if upstream.active.Load() != 0 {
			t.Errorf("%s has %d requests left", upstream, upstream.active.Load())
		}
		sum += upstream.turn
	}
	if sum != 0 {
		t.Errorf("turns add up to %d", sum)
	}
}

func TestParseAlgorithm(t *testing.T) {
	for name, want := range map[string]string{"": AlgorithmRandom, "random": AlgorithmRandom, "round-robin": AlgorithmRoundRobin, "least-connections": AlgorithmLeastConnections} {
		if got, err := ParseAlgorithm(name); err != nil || got != want {
			t.Errorf("%q: got %q %v", name, got, err)
		}
	}
	if _, err := ParseAlgorithm("ip-hash"); err == nil || !strings.Contains(err.Error(), "ip-hash") {
		t.Errorf("unknown name: %v", err)
	}
}

func BenchmarkPick(b *testing.B) {
	log, _ := logger.NewFmtLogger()
	m := NewLoadBalancer(&Options{Logger: log})
	defer m.Close()
	upstreams := []*Upstream{}
	for _, name := range []string{"a", "b", "c", "d"} {
		upstreams = append(upstreams, &Upstream{OriginIpOrDomain: name, Weight: 1})
	}
	for _, algorithm := range []string{AlgorithmRandom, AlgorithmRoundRobin, AlgorithmLeastConnections} {
		b.Run(algorithm, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					m.pickUpstream(upstreams, algorithm)
				}
			})
		})
	}
}
