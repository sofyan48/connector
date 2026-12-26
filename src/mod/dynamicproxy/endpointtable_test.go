package dynamicproxy

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// scanEndpoints compares the hostname with all names, the index must find the same endpoints
func scanEndpoints(table *EndpointTable, hostname string) []string {
	found := []string{}
	table.Range(func(_, value any) bool {
		ep := value.(*ProxyEndpoint)
		if ep.Disabled {
			return true
		}
		match, err := filepath.Match(ep.RootOrMatchingDomain, hostname)
		if err != nil {
			return true
		}
		for _, alias := range ep.MatchingDomainAlias {
			if aliasMatch, err := filepath.Match(alias, hostname); err == nil && aliasMatch {
				match = true
			}
		}
		if match {
			found = append(found, ep.RootOrMatchingDomain)
		}
		return true
	})
	slices.Sort(found)
	return found
}

func storeEndpoint(table *EndpointTable, name string, aliases ...string) *ProxyEndpoint {
	ep := &ProxyEndpoint{RootOrMatchingDomain: name, MatchingDomainAlias: aliases}
	table.Store(strings.ToLower(name), ep)
	return ep
}

func TestEndpointTableMatchesLikeFullScan(t *testing.T) {
	table := &EndpointTable{}
	storeEndpoint(table, "example.com", "www.example.com", "*.example.net", "Upper.example.com")
	storeEndpoint(table, "*.example.com", "example.com")
	storeEndpoint(table, "*.a.example.com")
	storeEndpoint(table, "Mixed.example.org")
	storeEndpoint(table, "shop?.example.org", "s[a-c].example.org")
	storeEndpoint(table, "*-dev.example.org", "a.*.example.org")
	storeEndpoint(table, "[bad", "alias-of-bad.example.org")
	storeEndpoint(table, "good.example.org", "[bad", "after-bad.example.org")
	storeEndpoint(table, `esc\*.example.org`)
	storeEndpoint(table, "off.example.com", "off-alias.example.org").Disabled = true

	hostnames := []string{
		"", ".", "/", "localhost", "10.0.0.5", "example.com", ".example.com", "example.com.",
		"www.example.com", "upper.example.com", "x.a.example.com", "x.y.example.com", "a/b.example.com",
		"example.net", "x.example.net", "x.y.example.net", "mixed.example.org", "shop1.example.org",
		"shop12.example.org", "sb.example.org", "sd.example.org", "x-dev.example.org", "a.b.example.org",
		"a.b.c.example.org", "alias-of-bad.example.org", "after-bad.example.org", "[bad", "esc*.example.org",
		"escx.example.org", "off.example.com", "off-alias.example.org", strings.Repeat(".", 5000) + "example.com",
	}
	check := func() {
		t.Helper()
		for _, hostname := range hostnames {
			got := []string{}
			for _, ep := range table.match(hostname) {
				got = append(got, ep.RootOrMatchingDomain)
			}
			slices.Sort(got)
			if want := scanEndpoints(table, hostname); !slices.Equal(got, want) {
				t.Errorf("%.40q: got %q, want %q", hostname, got, want)
			}
		}
	}
	check()

	//A catch-all host is found next to the others
	storeEndpoint(table, "*")
	check()
}

func TestGetProxyEndpointFromHostname(t *testing.T) {
	router := &Router{ProxyEndpoints: &EndpointTable{}}
	table := router.ProxyEndpoints
	expect := func(hostname string, want *ProxyEndpoint) {
		t.Helper()
		if got := router.GetProxyEndpointFromHostname(hostname); got != want {
			t.Errorf("%s: got %+v, want %+v", hostname, got, want)
		}
	}

	expect("shop.example.com", nil)
	wildcard := storeEndpoint(table, "*.example.com")
	expect("shop.example.com", wildcard)

	//The more specific wildcard wins
	specific := storeEndpoint(table, "*.eu.example.com")
	expect("shop.eu.example.com", specific)

	shop := storeEndpoint(table, "shop.example.com", "alias.example.org")
	expect("SHOP.example.com", shop)
	expect("alias.example.org", shop)

	//Disabled is changed in place, without storing the endpoint again
	shop.Disabled = true
	expect("shop.example.com", wildcard)
	expect("alias.example.org", nil)
	shop.Disabled = false
	expect("alias.example.org", shop)

	//A disabled host is returned if nothing else matches
	alone := storeEndpoint(table, "alone.example.org")
	alone.Disabled = true
	expect("alone.example.org", alone)

	//Replaced and removed endpoints
	replaced := storeEndpoint(table, "shop.example.com", "new.example.org")
	expect("alias.example.org", nil)
	expect("new.example.org", replaced)
	table.Delete("shop.example.com")
	expect("new.example.org", nil)
	expect("shop.example.com", wildcard)
}

// A finished change must be visible to every later lookup, also while others build the index
func TestEndpointTableConcurrentChanges(t *testing.T) {
	table := &EndpointTable{}
	stop := make(chan struct{})
	var readers, writers sync.WaitGroup
	for range 4 {
		readers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					table.match("unknown.example.org")
				}
			}
		})
	}
	for w := range 4 {
		writers.Go(func() {
			for i := range 200 {
				name := fmt.Sprintf("w%d-%d.example.com", w, i)
				alias := "alias-" + name
				ep := storeEndpoint(table, name, alias)
				if got := table.match(alias); len(got) != 1 || got[0] != ep {
					t.Errorf("%s not found after storing it", alias)
				}
				table.Delete(name)
				if got := table.match(alias); len(got) != 0 {
					t.Errorf("%s still found after deleting it", alias)
				}
			}
		})
	}
	writers.Wait()
	close(stop)
	readers.Wait()
}

func BenchmarkGetProxyEndpointFromHostname(b *testing.B) {
	for _, count := range []int{10, 2000} {
		router := &Router{ProxyEndpoints: &EndpointTable{}}
		for i := range count {
			storeEndpoint(router.ProxyEndpoints, fmt.Sprintf("shop%d.com", i), fmt.Sprintf("*.shop%d.com", i))
		}
		for name, hostname := range map[string]string{"exact": "shop7.com", "wildcard": "www.shop7.com", "unknown": "10.0.0.5"} {
			b.Run(fmt.Sprintf("%s/%d", name, count), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					router.GetProxyEndpointFromHostname(hostname)
				}
			})
		}
	}
}
