package secevents

/*
	secevents.go

	Records what the security features of the proxy detect: WAF rules, exploit
	patterns, scan protection and rate limits.

	Requests that repeat the same detection are counted in one event, so an attack
	with thousands of requests does not push everything else out of the list.

	The query, headers other than the User-Agent, and the body are never recorded as
	they can contain passwords or tokens.
*/

import (
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	MaxEvents   = 2000             //The oldest events are dropped above this
	mergeWindow = 10 * time.Minute //A repeated detection starts a new event after this pause
	maxTextLen  = 200              //Upper limit for text sent by the client
)

type Type string

const (
	TypeWAF       Type = "waf"       //Custom WAF rule
	TypeExploit   Type = "exploit"   //Block Common Exploits, Block AI and Crawlers
	TypeScan      Type = "scan"      //Scan protection
	TypeRateLimit Type = "ratelimit" //Rate limit exceeded
)

type Severity string

const (
	SeverityLow    Severity = "low"
	SeverityMedium Severity = "medium"
	SeverityHigh   Severity = "high"
)

type Action string

const (
	ActionBlocked Action = "blocked" //The request was rejected
	ActionBanned  Action = "banned"  //The client was banned, this request may still have been answered
	ActionPreview Action = "preview" //Only detected
)

// Event is a detection, or several equal ones of the same client
type Event struct {
	ID        uint64
	Type      Type
	Severity  Severity
	Action    Action
	Rule      string //What detected the request, e.g. "Rule 1000"
	Detail    string //Details of the last request
	IP        string
	Country   string //ISO code, empty if unknown
	Host      string
	Method    string //Method, path and User-Agent of the last request
	Path      string
	UserAgent string
	Count     int
	FirstSeen time.Time
	LastSeen  time.Time
}

type eventKey struct {
	Type   Type
	Action Action
	Rule   string
	IP     string
	Host   string
}

func (e *Event) key() eventKey {
	return eventKey{e.Type, e.Action, e.Rule, e.IP, e.Host}
}

// Store keeps the latest events in memory. It is safe for concurrent use, a nil Store records nothing
type Store struct {
	resolveCountry func(ip string) string
	now            func() time.Time

	mutex  sync.Mutex
	events []*Event //Ordered by ID
	latest map[eventKey]*Event
	nextID uint64
	dirty  bool //Changed since the last call of Snapshot
}

// New creates an empty Store. resolveCountry is optional and called once per event
func New(resolveCountry func(ip string) string) *Store {
	return &Store{
		resolveCountry: resolveCountry,
		now:            time.Now,
		latest:         map[eventKey]*Event{},
		nextID:         1,
	}
}

// Record adds a detection. ID, Country, Count and the times are filled in
func (s *Store) Record(event Event) {
	if s == nil {
		return
	}
	event.Detail = clean(event.Detail)
	event.Host = clean(event.Host)
	event.Method = clean(event.Method)
	event.Path = clean(event.Path)
	event.UserAgent = clean(event.UserAgent)

	if s.merge(&event) {
		return
	}
	if s.resolveCountry != nil {
		//Can be slow, so do not hold the lock
		event.Country = s.resolveCountry(event.IP)
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.mergeLocked(&event) {
		//Added by a concurrent request
		return
	}
	now := s.now()
	event.ID = s.nextID
	event.Count = 1
	event.FirstSeen = now
	event.LastSeen = now
	s.nextID++
	s.add(&event)
	s.dirty = true
}

func (s *Store) merge(event *Event) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.mergeLocked(event)
}

func (s *Store) mergeLocked(event *Event) bool {
	previous := s.latest[event.key()]
	now := s.now()
	if previous == nil || now.Sub(previous.LastSeen) > mergeWindow {
		return false
	}
	previous.Count++
	previous.LastSeen = now
	previous.Detail = event.Detail
	previous.Method = event.Method
	previous.Path = event.Path
	previous.UserAgent = event.UserAgent
	s.dirty = true
	return true
}

// add appends the event and drops the oldest ones, the mutex must be held
func (s *Store) add(event *Event) {
	s.events = append(s.events, event)
	s.latest[event.key()] = event
	for len(s.events) > MaxEvents {
		oldest := s.events[0]
		if s.latest[oldest.key()] == oldest {
			delete(s.latest, oldest.key())
		}
		s.events[0] = nil
		s.events = s.events[1:]
	}
}

// List returns a copy of all events, ordered by ID
func (s *Store) List() []Event {
	events := []Event{}
	if s == nil {
		return events
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	for _, event := range s.events {
		events = append(events, *event)
	}
	return events
}

// Filter selects events, empty fields match everything
type Filter struct {
	Type     Type
	Severity Severity
	Action   Action
	Search   string //Part of the IP, country, host, path, rule, detail or User-Agent, in any letter case
}

func (f *Filter) match(event *Event) bool {
	if (f.Type != "" && f.Type != event.Type) ||
		(f.Severity != "" && f.Severity != event.Severity) ||
		(f.Action != "" && f.Action != event.Action) {
		return false
	}
	if f.Search == "" {
		return true
	}
	search := strings.ToLower(f.Search)
	for _, text := range []string{event.IP, event.Country, event.Host, event.Path, event.Rule, event.Detail, event.UserAgent} {
		if strings.Contains(strings.ToLower(text), search) {
			return true
		}
	}
	return false
}

// Page is a part of the matching events, the last seen first
type Page struct {
	Events []Event
	Page   int //Starts with 1. The last page if a later one was requested
	Pages  int //At least 1
	Total  int //Number of matching events on all pages
}

// Query returns one page of the events that match the filter
func (s *Store) Query(filter Filter, page int, pageSize int) Page {
	matching := []Event{}
	for _, event := range s.List() {
		if filter.match(&event) {
			matching = append(matching, event)
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		if !matching[i].LastSeen.Equal(matching[j].LastSeen) {
			return matching[i].LastSeen.After(matching[j].LastSeen)
		}
		return matching[i].ID > matching[j].ID //Keeps the order stable between pages
	})

	pages := max(1, (len(matching)+pageSize-1)/pageSize)
	page = min(max(page, 1), pages)
	start := (page - 1) * pageSize
	return Page{
		Events: matching[start:min(start+pageSize, len(matching))],
		Page:   page,
		Pages:  pages,
		Total:  len(matching),
	}
}

// Snapshot returns all events if they changed since the last call, to save them
func (s *Store) Snapshot() (events []Event, changed bool) {
	s.mutex.Lock()
	changed = s.dirty
	s.dirty = false
	s.mutex.Unlock()
	if !changed {
		return nil, false
	}
	return s.List(), true
}

// Load replaces all events with saved ones
func (s *Store) Load(events []Event) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.events = nil
	s.latest = map[eventKey]*Event{}
	for _, event := range events {
		s.add(&event)
		s.nextID = max(s.nextID, event.ID+1)
	}
}

// Clear removes all events
func (s *Store) Clear() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.events = nil
	s.latest = map[eventKey]*Event{}
	s.dirty = true
}

// clean limits text sent by the client
func clean(text string) string {
	if len(text) > maxTextLen {
		text = text[:maxTextLen] + "..."
	}
	return strings.ToValidUTF8(text, "?")
}
