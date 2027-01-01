package access

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/sofyan48/connector/mod/netutils"
)

// The index has to find what comparing an address with every entry finds
func TestIPListMatchesLikeEachEntry(t *testing.T) {
	entries := []string{
		"10.0.0.0/8", "10.1.2.3/24", "192.168.1.5/32", "0.0.0.0/0", "203.0.*.*", "*.*.*.*", "198.51.100.*", "203.0.113.5",
		"2001:db8::/32", "2001:db8:1::1/128", "fe80::/10", "::/0", "::ffff:172.16.0.0/108", "::ffff:0:0/90", "2001:db8::5",
		"invalid", "", "10.0.0.0/33", "10.0.*", "10.0.*.0/24", "1.2.3.4.5",
	}
	addresses := []string{
		"10.1.2.3", "10.200.0.1", "192.168.1.5", "192.168.1.6", "203.0.113.5", "198.51.100.77", "172.16.5.5", "172.32.0.1",
		"2001:db8::5", "2001:db8:1::1", "2001:DB8::5", "fe80::1%eth0", "fe80::1", "::1", "::ffff:10.1.2.3", "::ffff:203.0.113.5", "", "invalid", "a.b.c.d", "10.1.2",
	}
	random := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		ip := fmt.Sprintf("%d.%d.%d.%d", random.IntN(4)+9, random.IntN(3), random.IntN(3), random.IntN(256))
		addresses = append(addresses, ip)
		entries = append(entries, fmt.Sprintf("%s/%d", ip, random.IntN(33)))
	}

	for _, entry := range entries {
		source := map[string]string{entry: "comment"}
		rule := &AccessRule{BlackListIP: &source, WhiteListIP: &source}
		for _, ip := range addresses {
			matches := netutils.MatchIpWildcard(ip, entry) || netutils.MatchIpCIDR(ip, entry)
			if got := rule.IsIPWhitelisted(ip); got != matches {
				t.Errorf("whitelist %q, address %q: got %v", entry, ip, got)
			}
			if got := rule.IsIPBlacklisted(ip); got != (matches || ip == entry) {
				t.Errorf("blacklist %q, address %q: got %v", entry, ip, got)
			}
		}
	}
}

// A change has to apply to the next request
func TestIPListFollowsChanges(t *testing.T) {
	folder := t.TempDir()
	rule := &AccessRule{ID: "test", BlackListIP: &map[string]string{}, WhiteListIP: &map[string]string{},
		parent: &Controller{Options: &Options{ConfigFolder: folder}}}
	const ip, entry = "203.0.113.5", "203.0.113.0/24"
	for range 3 {
		if rule.IsIPBlacklisted(ip) || rule.IsIPWhitelisted(ip) {
			t.Fatal("found in an empty list")
		}
		rule.AddIPToBlackList(entry, "attacker")
		rule.AddIPToWhiteList(entry, "office")
		if !rule.IsIPBlacklisted(ip) || !rule.IsIPWhitelisted(ip) {
			t.Fatal("added entry not found")
		}
		rule.RemoveIPFromBlackList(entry)
		rule.RemoveIPFromWhiteList(entry)
	}
}

func BenchmarkIsIPBlacklisted(b *testing.B) {
	for _, size := range []int{100, 10000} {
		source := map[string]string{}
		for i := range size {
			source[fmt.Sprintf("10.%d.%d.0/24", i/256, i%256)] = ""
		}
		rule := &AccessRule{BlackListIP: &source}
		b.Run(fmt.Sprintf("entries=%d", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				rule.IsIPBlacklisted("203.0.113.5")
			}
		})
	}
}
