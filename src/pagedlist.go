package main

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"sort"
	"strings"

	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/utils"
)

/*
	pagedlist.go

	Order, search and filters of the lists that the admin panel loads page by page.
	Without a page parameter, their APIs return all entries, as plugins expect.
*/

// sendPageOf handles a request that has a page parameter and returns true.
// It returns false if the caller has to send the whole list. The items must be in a fixed order.
func sendPageOf[T any](w http.ResponseWriter, r *http.Request, items func() []T, keep func(query utils.PageQuery, item T) bool) bool {
	query, paged, err := utils.ParsePageQuery(r)
	if err != nil {
		utils.SendErrorResponse(w, err.Error())
		return true
	}
	if !paged {
		return false
	}
	js, _ := json.Marshal(utils.Paginate(items(), query, func(item T) bool { return keep(query, item) }))
	utils.SendJSONResponse(w, string(js))
	return true
}

// paginateHosts returns one page of the hosts, sorted by hostname. The search finds a part of
// a hostname, an alias or an active upstream.
func paginateHosts(hosts []*dynamicproxy.ProxyEndpoint, query utils.PageQuery, tag string) utils.Page[*dynamicproxy.ProxyEndpoint] {
	sortHosts(hosts)
	return utils.Paginate(hosts, query, func(host *dynamicproxy.ProxyEndpoint) bool {
		if tag != "" && !utils.StringInArray(host.Tags, tag) {
			return false
		}
		texts := append([]string{host.RootOrMatchingDomain}, host.MatchingDomainAlias...)
		for _, origin := range host.ActiveOrigins {
			texts = append(texts, origin.OriginIpOrDomain)
		}
		return query.Matches(texts...)
	})
}

func sortHosts(hosts []*dynamicproxy.ProxyEndpoint) {
	sort.Slice(hosts, func(i, j int) bool {
		return hosts[i].RootOrMatchingDomain < hosts[j].RootOrMatchingDomain
	})
}

// copyHostsWithoutPasswords returns copies that are safe to send to the client
func copyHostsWithoutPasswords(hosts []*dynamicproxy.ProxyEndpoint) []*dynamicproxy.ProxyEndpoint {
	results := []*dynamicproxy.ProxyEndpoint{}
	for _, host := range hosts {
		thisEndpoint := dynamicproxy.CopyEndpoint(host)
		cleanedCredentials := []*dynamicproxy.BasicAuthCredentials{}
		for _, user := range thisEndpoint.AuthenticationProvider.BasicAuthCredentials {
			cleanedCredentials = append(cleanedCredentials, &dynamicproxy.BasicAuthCredentials{
				Username:     user.Username,
				PasswordHash: "",
			})
		}
		thisEndpoint.AuthenticationProvider.BasicAuthCredentials = cleanedCredentials
		results = append(results, thisEndpoint)
	}
	return results
}

// sortByAddress sorts entries by their IP address or CIDR in numeric order.
// Other notations, such as wildcards, come last.
func sortByAddress[T any](entries []T, addressOf func(entry T) string) {
	parse := func(text string) netip.Addr {
		text, _, _ = strings.Cut(text, "/")
		address, _ := netip.ParseAddr(text)
		return address
	}
	sort.Slice(entries, func(i, j int) bool {
		textA, textB := addressOf(entries[i]), addressOf(entries[j])
		a, b := parse(textA), parse(textB)
		if a.IsValid() != b.IsValid() {
			return a.IsValid()
		}
		if a != b {
			return a.Less(b)
		}
		return textA < textB
	})
}
