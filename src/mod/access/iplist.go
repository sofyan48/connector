package access

import (
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
)

/*
	iplist.go

	Finds an address in a blacklist or whitelist without comparing it with every entry, as
	this is done for each request. The results are those of netutils.MatchIpWildcard and
	netutils.MatchIpCIDR.
*/

// ipList is an index of the entries of a list. An entry is an address, a CIDR range or an IPv4
// address with wildcards such as 10.0.*.*
type ipList struct {
	source    *map[string]string //The list this was made from
	ranges    map[netip.Prefix]string
	bitsV4    []int //The different lengths of the IPv4 ranges
	bitsV6    []int
	wildcards []ipWildcard
}

type ipWildcard struct {
	octets  []string
	comment string
}

// cachedIPList returns the index of a list. Changes to a list replace its map, so the index is
// made again if that is a different one
func cachedIPList(cache *atomic.Pointer[ipList], source *map[string]string) *ipList {
	if list := cache.Load(); list != nil && list.source == source {
		return list
	}
	list := newIPList(source)
	cache.Store(list)
	return list
}

func newIPList(source *map[string]string) *ipList {
	list := &ipList{source: source, ranges: map[netip.Prefix]string{}}
	for entry, comment := range *source {
		if _, network, err := net.ParseCIDR(entry); err == nil {
			prefix := prefixOf(network)
			list.ranges[prefix] = comment
			lengths := &list.bitsV6
			if prefix.Addr().Is4() {
				lengths = &list.bitsV4
			}
			if !slices.Contains(*lengths, prefix.Bits()) {
				*lengths = append(*lengths, prefix.Bits())
			}
		} else if octets := strings.Split(entry, "."); len(octets) == 4 && slices.Contains(octets, "*") {
			list.wildcards = append(list.wildcards, ipWildcard{octets, comment})
		}
	}
	return list
}

// prefixOf converts a parsed CIDR range. A range of IPv4 addresses that are written as IPv6, such
// as ::ffff:10.0.0.0/104, contains the IPv4 addresses
func prefixOf(network *net.IPNet) netip.Prefix {
	ones, bits := network.Mask.Size()
	if ipv4 := network.IP.To4(); ipv4 != nil {
		return netip.PrefixFrom(netip.AddrFrom4([4]byte(ipv4)), ones-(bits-32))
	}
	return netip.PrefixFrom(netip.AddrFrom16([16]byte(network.IP.To16())), ones)
}

// match returns the comment of a range or wildcard that contains the address
func (list *ipList) match(ipAddr string) (comment string, found bool) {
	if len(list.wildcards) > 0 {
		if octets := strings.Split(ipAddr, "."); len(octets) == 4 {
			for _, wildcard := range list.wildcards {
				if wildcard.match(octets) {
					return wildcard.comment, true
				}
			}
		}
	}
	if len(list.ranges) == 0 {
		return "", false
	}

	//Without the scope, e.g. fe80::1%eth0
	ipAddr, _, _ = strings.Cut(ipAddr, "%")
	ip := net.ParseIP(ipAddr)
	if ip == nil {
		return "", false
	}
	addr, _ := netip.AddrFromSlice(ip)
	addr = addr.Unmap()
	lengths := list.bitsV6
	if addr.Is4() {
		lengths = list.bitsV4
	}
	for _, bits := range lengths {
		if prefix, err := addr.Prefix(bits); err == nil {
			if comment, found = list.ranges[prefix]; found {
				return comment, true
			}
		}
	}
	return "", false
}

func (w ipWildcard) match(octets []string) bool {
	for i, octet := range w.octets {
		if octet != "*" && octet != octets[i] {
			return false
		}
	}
	return true
}
