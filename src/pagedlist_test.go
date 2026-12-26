package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/utils"
)

func TestPaginateHosts(t *testing.T) {
	hosts := []*dynamicproxy.ProxyEndpoint{}
	// In reverse, to check that the result is sorted
	for i := 45; i >= 1; i-- {
		host := &dynamicproxy.ProxyEndpoint{
			RootOrMatchingDomain: fmt.Sprintf("host%02d.example.com", i),
			MatchingDomainAlias:  []string{fmt.Sprintf("Alias%02d.example.net", i)},
			ActiveOrigins:        []*loadbalance.Upstream{{OriginIpOrDomain: fmt.Sprintf("10.0.0.%d:80", i)}},
		}
		if i%2 == 0 {
			host.Tags = []string{"even"}
		}
		hosts = append(hosts, host)
	}

	tests := []struct {
		name   string
		page   int
		search string
		tag    string
		total  int
		first  string
	}{
		{"first page", 1, "", "", 45, "host01.example.com"},
		{"last page", 3, "", "", 45, "host41.example.com"},
		{"tag", 2, "", "even", 22, "host42.example.com"},
		{"search finds a host of another page", 1, "host44", "", 1, "host44.example.com"},
		{"search alias", 1, "alias07", "", 1, "host07.example.com"},
		{"search upstream", 1, "10.0.0.33", "", 1, "host33.example.com"},
		{"search and tag", 1, "host07", "even", 0, ""},
	}
	for _, test := range tests {
		got := paginateHosts(hosts, utils.PageQuery{Page: test.page, PageSize: 20, Search: test.search}, test.tag)
		first := ""
		if len(got.Items) > 0 {
			first = got.Items[0].RootOrMatchingDomain
		}
		if got.Total != test.total || first != test.first {
			t.Errorf("%s: got %d hosts from %q, want %d from %q", test.name, got.Total, first, test.total, test.first)
		}
	}
}

func TestSortByAddress(t *testing.T) {
	got := []string{"192.0.2.10", "2001:db8::1", "172.16.*.*", "192.0.2.2", "10.0.0.0/8", "10.0.0.0/16"}
	sortByAddress(got, func(address string) string { return address })
	want := []string{"10.0.0.0/16", "10.0.0.0/8", "192.0.2.2", "192.0.2.10", "2001:db8::1", "172.16.*.*"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSendPageOf(t *testing.T) {
	items := func() []string { return []string{"a", "b"} }
	keep := func(query utils.PageQuery, item string) bool { return query.Matches(item) }
	for query, want := range map[string]string{
		"":                  "", // The caller sends the whole list
		"page=1&pageSize=1": `{"Items":["a"],"Total":2,"Page":1,"Pages":2,"PageSize":1}`,
		"page=1&search=B":   `{"Items":["b"],"Total":1,"Page":1,"Pages":1,"PageSize":20}`,
		"page=0":            `{"error":"page must be a number from 1"}`,
	} {
		recorder := httptest.NewRecorder()
		sent := sendPageOf(recorder, httptest.NewRequest(http.MethodGet, "/?"+query, nil), items, keep)
		if sent != (want != "") || recorder.Body.String() != want {
			t.Errorf("%q: got sent %t, body %s, want %s", query, sent, recorder.Body.String(), want)
		}
	}
}
