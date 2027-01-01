package statistic

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Long names sent by clients must not stay in memory, neither as keys nor behind a part of them
func TestLongNamesAreNotKept(t *testing.T) {
	c := &Collector{DailySummary: NewDailySummary(), incr: newIncrFn(20000)}
	heap := func() uint64 {
		runtime.GC()
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	before := heap()
	const requests, size = 100, 500000
	for i := range requests {
		long := fmt.Sprint(i, "-") + strings.Repeat("x", size)
		c.RecordRequest(RequestInfo{
			IpAddr: long, RequestMethod: long, Target: long, Upstream: long, UserAgent: long, Referer: long, StatusCode: 200, Succ: true,
			//The path is short, but a part of the long URL
			RequestURL: fmt.Sprintf("a.test/p%d?%s", i, long),
		})
	}
	for deadline := time.Now().Add(20 * time.Second); mapLen(c.DailySummary.HostPaths) < requests; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("only %d requests recorded", mapLen(c.DailySummary.HostPaths))
		}
	}
	time.Sleep(200 * time.Millisecond)
	if after := heap(); after > before+5*size {
		t.Errorf("%d KB are kept", (after-before)/1000)
	}
	for name, m := range map[string]*sync.Map{"host": c.DailySummary.DownstreamHostnames, "method": c.DailySummary.RequestMethods,
		"upstream": c.DailySummary.UpstreamHostnames, "IP": c.DailySummary.RequestClientIp} {
		if got := mapLen(m); got != requests {
			t.Errorf("%d keys for %s", got, name)
		}
		m.Range(func(key, _ any) bool {
			if len(key.(string)) > MaxStatKeyLength {
				t.Errorf("%s has %d bytes", name, len(key.(string)))
			}
			return true
		})
	}
}
