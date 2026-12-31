package secevents

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestStore() (*Store, *time.Time) {
	now := time.Unix(1000, 0)
	s := New(func(ip string) string { return "ID" })
	s.now = func() time.Time { return now }
	return s, &now
}

func TestMerge(t *testing.T) {
	s, now := newTestStore()
	event := Event{Type: TypeWAF, Action: ActionBlocked, Rule: "Rule 1", IP: "198.51.100.1", Host: "a.local", Path: "/1"}
	s.Record(event)
	*now = now.Add(9 * time.Minute)
	event.Path = "/2"
	s.Record(event)
	*now = now.Add(9 * time.Minute) //Within the window of the last request
	s.Record(event)

	list := s.List()
	if len(list) != 1 || list[0].Count != 3 || list[0].Path != "/2" || list[0].Country != "ID" ||
		list[0].LastSeen.Sub(list[0].FirstSeen) != 18*time.Minute {
		t.Fatalf("repeated detections not merged: %+v", list)
	}

	for _, change := range []func(*Event){
		func(e *Event) { e.IP = "198.51.100.2" },
		func(e *Event) { e.Host = "b.local" },
		func(e *Event) { e.Rule = "Rule 2" },
		func(e *Event) { e.Action = ActionPreview },
	} {
		other := event
		change(&other)
		s.Record(other)
	}
	if got := len(s.List()); got != 5 {
		t.Errorf("different detections were merged, got %d events", got)
	}

	*now = now.Add(11 * time.Minute)
	s.Record(event)
	if got := len(s.List()); got != 6 {
		t.Errorf("want a new event after a pause, got %d events", got)
	}
}

func TestLimitsAndConcurrency(t *testing.T) {
	s, _ := newTestStore()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 3000 {
				s.Record(Event{Rule: "r", IP: fmt.Sprint(i), Path: strings.Repeat("x", 5000) + "\xff"})
			}
		}()
	}
	wg.Wait()
	list := s.List()
	if len(list) != MaxEvents || len(s.latest) > MaxEvents {
		t.Errorf("got %d events and %d keys, want at most %d", len(list), len(s.latest), MaxEvents)
	}
	if len(list[0].Path) > maxTextLen+3 {
		t.Error("client text not shortened")
	}
}

func TestSaveAndLoad(t *testing.T) {
	s, _ := newTestStore()
	event := Event{Type: TypeScan, Rule: "r", IP: "198.51.100.1"}
	s.Record(event)
	saved, changed := s.Snapshot()
	if _, again := s.Snapshot(); !changed || again {
		t.Error("only changed events must be saved")
	}
	js, _ := json.Marshal(saved)
	restored := []Event{}
	if err := json.Unmarshal(js, &restored); err != nil {
		t.Fatal(err)
	}

	s, _ = newTestStore()
	s.Load(restored)
	s.Record(event)
	event.Rule = "other"
	s.Record(event)
	list := s.List()
	if len(list) != 2 || list[0].Count != 2 || list[1].ID <= list[0].ID {
		t.Errorf("events not continued after a restart: %+v", list)
	}
	s.Clear()
	if _, changed := s.Snapshot(); !changed || len(s.List()) != 0 {
		t.Error("events not cleared")
	}
	(*Store)(nil).Record(event) //Must not panic
}

func TestQuery(t *testing.T) {
	s, now := newTestStore()
	for i := range 45 {
		*now = now.Add(time.Second)
		event := Event{Type: TypeWAF, Severity: SeverityMedium, Action: ActionBlocked, Rule: "Rule 1", IP: fmt.Sprintf("198.51.100.%d", i), Path: "/Admin"}
		if i < 3 {
			event.Type, event.Action = TypeScan, ActionBanned
		}
		s.Record(event)
	}

	seen := map[uint64]bool{}
	for page, want := range map[int]int{1: 20, 2: 20, 3: 5} {
		got := s.Query(Filter{}, page, 20)
		if len(got.Events) != want || got.Page != page || got.Pages != 3 || got.Total != 45 {
			t.Errorf("page %d: got %d events, page %d of %d, total %d", page, len(got.Events), got.Page, got.Pages, got.Total)
		}
		for _, event := range got.Events {
			seen[event.ID] = true
		}
	}
	if len(seen) != 45 {
		t.Errorf("pages show %d different events, want 45", len(seen))
	}
	if got := s.Query(Filter{}, 1, 20); got.Events[0].IP != "198.51.100.44" {
		t.Errorf("last seen event must come first, got %s", got.Events[0].IP)
	}
	for page, want := range map[int]int{-1: 1, 0: 1, 99: 3} {
		if got := s.Query(Filter{}, page, 20); got.Page != want {
			t.Errorf("page %d: got page %d, want %d", page, got.Page, want)
		}
	}

	for _, c := range []struct {
		filter Filter
		want   int
	}{
		{Filter{Type: TypeScan}, 3},
		{Filter{Action: ActionBlocked}, 42},
		{Filter{Severity: SeverityHigh}, 0},
		{Filter{Search: "/aDMIN"}, 45},
		{Filter{Search: "198.51.100.44"}, 1}, //Not on the first page of the oldest events
		{Filter{Type: TypeWAF, Search: "198.51.100.2"}, 10},
	} {
		got := s.Query(c.filter, 1, 20)
		if got.Total != c.want || got.Events == nil {
			t.Errorf("%+v: got %d events, want %d", c.filter, got.Total, c.want)
		}
	}
}

func TestSamples(t *testing.T) {
	s, now := newTestStore()
	for i := range maxSamples + 3 {
		*now = now.Add(time.Second)
		s.Record(Event{Rule: "r", IP: "198.51.100.1", Path: fmt.Sprint("/", i), Samples: []Sample{{
			Response: &Response{StatusCode: 200 + i}, Findings: make([]Finding, maxFindings+4)}}})
		if i == 0 {
			//A list handed out before must not change
			first := s.List()
			defer func() {
				if len(first[0].Samples) != 1 || first[0].Samples[0].Path != "/0" {
					t.Errorf("earlier list changed: %+v", first)
				}
			}()
		}
	}
	samples := s.List()[0].Samples
	if len(samples) != maxSamples || len(samples[0].Findings) != maxFindings {
		t.Fatalf("got %d samples: %+v", len(samples), samples)
	}
	for i, sample := range samples {
		last := maxSamples + 2 - i
		if sample.Path != fmt.Sprint("/", last) || sample.Response.StatusCode != 200+last || !sample.Time.Equal(now.Add(-time.Duration(i)*time.Second)) {
			t.Errorf("sample %d: got %+v", i, sample)
		}
	}
	//Events saved by an older version have no samples
	s.Load([]Event{{ID: 1, Rule: "r", IP: "198.51.100.1", LastSeen: *now}})
	s.Record(Event{Rule: "r", IP: "198.51.100.1"})
	if got := s.List(); len(got) != 1 || len(got[0].Samples) != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestGet(t *testing.T) {
	s, _ := newTestStore()
	s.Record(Event{Rule: "a", IP: "198.51.100.1"})
	s.Record(Event{Rule: "b", IP: "198.51.100.1"})
	if event, ok := s.Get(2); !ok || event.Rule != "b" {
		t.Errorf("got %+v, %v", event, ok)
	}
	if _, ok := s.Get(9); ok {
		t.Error("found an event that does not exist")
	}
}
