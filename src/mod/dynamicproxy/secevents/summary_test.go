package secevents

import (
	"fmt"
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	s, now := newTestStore()
	if got := s.Summary(); got.Events != 0 || !got.Since.IsZero() || got.Rules.Items == nil {
		t.Errorf("unexpected summary without events: %+v", got)
	}

	start := *now
	s.Record(Event{Type: TypeWAF, Severity: SeverityHigh, Action: ActionBlocked, Rule: "Rule 1", IP: "198.51.100.1", Host: "a.local"})
	*now = now.Add(25 * time.Hour)
	for range 3 { //One event with 3 requests
		s.Record(Event{Type: TypeThreat, Severity: SeverityLow, Action: ActionPreview, Rule: "SQL injection", IP: "198.51.100.2", Host: "a.local"})
	}
	s.Record(Event{Type: TypeWAF, Severity: SeverityHigh, Action: ActionBlocked, Rule: "Rule 1", IP: "198.51.100.2", Host: "b.local"})

	got := s.Summary()
	if got.Events != 3 || got.Requests != 5 || got.Recent != 2 || !got.Since.Equal(start) {
		t.Errorf("got %d events, %d requests, %d recent ones since %v", got.Events, got.Requests, got.Recent, got.Since)
	}
	if got.Severities[SeverityHigh] != 2 || got.Severities[SeverityLow] != 1 || got.Actions[ActionBlocked] != 2 || got.Actions[ActionPreview] != 1 {
		t.Errorf("got severities %v and actions %v", got.Severities, got.Actions)
	}
	if len(got.ClientIPs) != 2 || got.Clients.Items[0] != (Ranked{"198.51.100.2", 4}) || got.Hosts.Items[0] != (Ranked{"a.local", 4}) ||
		got.Rules.Items[0] != (Ranked{"SQL injection", 3}) {
		t.Errorf("got clients %v, hosts %v and rules %v", got.Clients, got.Hosts, got.Rules)
	}
}

func TestRankLimit(t *testing.T) {
	counts := map[string]int{"most": 10}
	for i := range maxRanked + 10 {
		counts[fmt.Sprintf("%03d", i)] = 1
	}
	got := rank(counts)
	if len(got.Items) != maxRanked || got.Distinct != maxRanked+11 || got.Total != maxRanked+20 || got.Items[0].Key != "most" || got.Items[1].Key != "000" {
		t.Errorf("got %d of %d entries with %d requests, first %v", len(got.Items), got.Distinct, got.Total, got.Items[:2])
	}
}
