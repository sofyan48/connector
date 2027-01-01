package secevents

/*
	summary.go

	Totals of all kept events, to see what happened without reading the list
*/

import (
	"cmp"
	"slices"
	"time"
)

const (
	recentWindow = 24 * time.Hour
	maxRanked    = 50 //Entries of a ranking
)

// Ranked is an entry of a Ranking
type Ranked struct {
	Key   string
	Count int //Number of requests
}

// Ranking has the entries with the most requests, the largest first
type Ranking struct {
	Items    []Ranked
	Total    int //Requests of all entries, including those that are not in Items
	Distinct int //Number of all entries
}

// Summary describes all kept events. Severities and actions are counted in events, not in requests
type Summary struct {
	Events     int
	Requests   int
	Recent     int       //Events that were seen in the last 24 hours
	Since      time.Time //First detection of the kept events, zero if there are none
	Severities map[Severity]int
	Actions    map[Action]int
	Rules      Ranking
	Clients    Ranking
	Hosts      Ranking
	//Every client address, for the caller to look up
	ClientIPs []string `json:"-"`
}

// Summary returns the totals of all kept events
func (s *Store) Summary() Summary {
	summary := Summary{Severities: map[Severity]int{}, Actions: map[Action]int{}}
	rules, clients, hosts := map[string]int{}, map[string]int{}, map[string]int{}
	events := s.List()
	for _, event := range events {
		summary.Events++
		summary.Requests += event.Count
		summary.Severities[event.Severity]++
		summary.Actions[event.Action]++
		if s.now().Sub(event.LastSeen) <= recentWindow {
			summary.Recent++
		}
		if summary.Since.IsZero() || event.FirstSeen.Before(summary.Since) {
			summary.Since = event.FirstSeen
		}
		rules[event.Rule] += event.Count
		clients[event.IP] += event.Count
		hosts[event.Host] += event.Count
	}
	summary.Rules, summary.Clients, summary.Hosts = rank(rules), rank(clients), rank(hosts)
	for ip := range clients {
		summary.ClientIPs = append(summary.ClientIPs, ip)
	}
	return summary
}

func rank(counts map[string]int) Ranking {
	ranking := Ranking{Items: []Ranked{}, Distinct: len(counts)}
	for key, count := range counts {
		ranking.Items = append(ranking.Items, Ranked{key, count})
		ranking.Total += count
	}
	slices.SortFunc(ranking.Items, func(a, b Ranked) int {
		//The key keeps the order stable between calls
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Key, b.Key))
	})
	ranking.Items = ranking.Items[:min(len(ranking.Items), maxRanked)]
	return ranking
}
