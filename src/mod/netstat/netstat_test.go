package netstat

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var testStart = time.UnixMilli(1_700_000_000_000)

func TestRecord(t *testing.T) {
	n := newBuffers(3, testStart, nil)
	n.record(RawFlowStat{RX: 1000, TX: 500}, testStart)
	if n.history()[2] != (FlowStat{Time: testStart.UnixMilli()}) {
		t.Errorf("the first measurement was recorded: %+v", n.history())
	}
	n.record(RawFlowStat{RX: 3000, TX: 600}, testStart.Add(time.Second))
	n.record(RawFlowStat{RX: 7000, TX: 600}, testStart.Add(3*time.Second)) //One tick missed
	n.record(RawFlowStat{RX: 100, TX: 700}, testStart.Add(4*time.Second))  //Counter reset

	base := testStart.UnixMilli()
	want := []FlowStat{{base + 1000, 2000, 100}, {base + 3000, 2000, 0}, {base + 4000, 0, 100}}
	for i, got := range n.history() {
		if got != want[i] {
			t.Errorf("sample %d: got %+v, want %+v", i, got, want[i])
		}
	}
}

func TestSlowSubscriber(t *testing.T) {
	n := newBuffers(3, testStart, nil)
	_, samples := n.subscribe()
	for i := range cap(samples) + 2 {
		n.record(RawFlowStat{}, testStart.Add(time.Duration(i)*time.Second))
	}
	count := 0
	for range samples { //Ends because the channel is closed
		count++
	}
	if count != cap(samples) || len(n.subscribers) != 0 {
		t.Errorf("got %d samples, %d subscribers left", count, len(n.subscribers))
	}
	n.unsubscribe(samples)
}

func TestStream(t *testing.T) {
	n := newBuffers(3, testStart, nil)
	n.record(RawFlowStat{}, testStart)
	server := httptest.NewServer(http.HandlerFunc(n.HandleNetworkInterfaceStatsStream))
	defer server.Close()

	response, err := http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if got := response.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Errorf("content type %q", got)
	}
	lines := bufio.NewScanner(response.Body)
	next := func(event string, data any) {
		t.Helper()
		current := ""
		for lines.Scan() {
			if name, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
				current = name
			}
			if js, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				if err := json.Unmarshal([]byte(js), data); err != nil || current != event {
					t.Fatalf("got event %q with %s", current, js)
				}
				return
			}
		}
		t.Fatalf("stream ended before %q", event)
	}

	history := []FlowStat{}
	next("history", &history)
	if len(history) != 3 {
		t.Errorf("got %d samples", len(history))
	}
	sample := FlowStat{}
	n.record(RawFlowStat{RX: 80, TX: 8}, testStart.Add(time.Second))
	next("sample", &sample)
	if sample != (FlowStat{testStart.UnixMilli() + 1000, 80, 8}) {
		t.Errorf("unexpected sample %+v", sample)
	}

	n.Close()
	n.Close()
	for lines.Scan() {
		if lines.Text() != "" {
			t.Errorf("unexpected line after closing: %q", lines.Text())
		}
	}
	if err := lines.Err(); err != nil {
		t.Errorf("stream not ended properly: %v", err)
	}
}

func TestStreamDisconnect(t *testing.T) {
	n := newBuffers(3, testStart, nil)
	server := httptest.NewServer(http.HandlerFunc(n.HandleNetworkInterfaceStatsStream))
	defer server.Close()
	response, err := http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	for range 100 {
		n.mu.Lock()
		left := len(n.subscribers)
		n.mu.Unlock()
		if left == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the subscriber was not removed")
}
