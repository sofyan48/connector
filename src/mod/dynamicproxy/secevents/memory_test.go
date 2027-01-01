package secevents

import (
	"fmt"
	"net/url"
	"runtime"
	"strings"
	"testing"
)

// The short path of a long URL must not keep the whole URL in memory
func TestLongURLIsNotKept(t *testing.T) {
	s := New(nil)
	heap := func() uint64 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	before := heap()
	const size = 500000
	for i := range 100 {
		target, err := url.ParseRequestURI(fmt.Sprintf("/p%d?%s", i, strings.Repeat("x", size)))
		if err != nil {
			t.Fatal(err)
		}
		s.Record(Event{Path: target.Path, IP: fmt.Sprint("192.0.2.", i)})
	}
	if after := heap(); after > before+5*size {
		t.Errorf("%d KB are kept", (after-before)/1000)
	}
	runtime.KeepAlive(s)
}
