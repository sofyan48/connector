package dynamicproxy

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

/*
	endpointtable.go

	The proxy endpoints of the router with an index of their names, so that finding
	the endpoint of a hostname does not compare it with every name of every endpoint.
*/

// EndpointTable maps lowercase matching domains to their *ProxyEndpoint. The zero value is
// ready to use. The names and aliases of a stored endpoint must not be changed, store an
// edited copy instead. Other fields, such as Disabled, may change.
type EndpointTable struct {
	endpoints  sync.Map
	generation atomic.Uint64 //Increased after each change
	index      atomic.Pointer[endpointIndex]
	buildMutex sync.Mutex //Lets only one request build the index
}

type endpointIndex struct {
	generation uint64
	literals   map[string][]*ProxyEndpoint //Names without wildcard
	suffixes   map[string][]*ProxyEndpoint //".example.com" for the name "*.example.com"
	maxSuffix  int                         //Length of the longest suffix
	patterns   []endpointPattern           //All other wildcards
}

type endpointPattern struct {
	pattern  string
	endpoint *ProxyEndpoint
}

func (t *EndpointTable) Load(key any) (any, bool) { return t.endpoints.Load(key) }

func (t *EndpointTable) Range(f func(key, value any) bool) { t.endpoints.Range(f) }

func (t *EndpointTable) Store(key, value any) {
	t.endpoints.Store(key, value)
	t.generation.Add(1)
}

func (t *EndpointTable) Delete(key any) {
	t.endpoints.Delete(key)
	t.generation.Add(1)
}

// currentIndex returns the index, which is built again after a change
func (t *EndpointTable) currentIndex() *endpointIndex {
	if index := t.index.Load(); index != nil && index.generation == t.generation.Load() {
		return index
	}

	t.buildMutex.Lock()
	defer t.buildMutex.Unlock()
	//Read before the endpoints: a change while building makes this index outdated
	generation := t.generation.Load()
	if index := t.index.Load(); index != nil && index.generation == generation {
		return index
	}
	index := &endpointIndex{
		generation: generation,
		literals:   map[string][]*ProxyEndpoint{},
		suffixes:   map[string][]*ProxyEndpoint{},
	}
	t.endpoints.Range(func(_, value any) bool {
		if endpoint, ok := value.(*ProxyEndpoint); ok {
			index.add(endpoint)
		}
		return true
	})
	t.index.Store(index)
	return index
}

func (index *endpointIndex) add(endpoint *ProxyEndpoint) {
	if _, err := filepath.Match(endpoint.RootOrMatchingDomain, ""); err != nil {
		//Bad pattern. Skip this rule with its aliases
		return
	}
	for _, name := range append([]string{endpoint.RootOrMatchingDomain}, endpoint.MatchingDomainAlias...) {
		if _, err := filepath.Match(name, ""); err != nil {
			//Bad pattern. Skip this alias
			continue
		}
		suffix, isSubdomainWildcard := strings.CutPrefix(name, "*.")
		switch {
		case !strings.ContainsAny(name, `*?[\`):
			index.literals[name] = append(index.literals[name], endpoint)
		case isSubdomainWildcard && !strings.ContainsAny(suffix, `*?[\`):
			suffix = "." + suffix
			index.suffixes[suffix] = append(index.suffixes[suffix], endpoint)
			index.maxSuffix = max(index.maxSuffix, len(suffix))
		default:
			index.patterns = append(index.patterns, endpointPattern{name, endpoint})
		}
	}
}

// match returns the enabled endpoints with a name or alias that matches the hostname
func (t *EndpointTable) match(hostname string) []*ProxyEndpoint {
	index := t.currentIndex()
	var matches []*ProxyEndpoint
	add := func(endpoints ...*ProxyEndpoint) {
		for _, endpoint := range endpoints {
			if !endpoint.Disabled && !slices.Contains(matches, endpoint) {
				matches = append(matches, endpoint)
			}
		}
	}

	add(index.literals[hostname]...)
	//The hostname comes from the client, so do not look up suffixes longer than any known one
	for i := max(0, len(hostname)-index.maxSuffix); i < len(hostname); i++ {
		if hostname[i] != '.' {
			continue
		}
		if endpoints := index.suffixes[hostname[i:]]; len(endpoints) > 0 {
			//The wildcard does not match path separators
			if match, _ := filepath.Match("*"+hostname[i:], hostname); match {
				add(endpoints...)
			}
		}
	}
	for _, p := range index.patterns {
		if match, _ := filepath.Match(p.pattern, hostname); match {
			add(p.endpoint)
		}
	}
	return matches
}
