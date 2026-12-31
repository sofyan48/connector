package access

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"

	"github.com/sofyan48/connector/mod/netutils"
	"github.com/sofyan48/connector/mod/utils"
)

/*
	TrustedProxy.go

	Module to handle trusted proxy IPs
*/

//go:embed default_trusted_proxies.csv
var defaultTrustedProxiesCSV string

// Check if an IP is a trusted proxy (supports both single IPs and CIDRs)
func (c *Controller) IsTrustedProxy(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}

	// Fast path: exact IP match via direct map lookup - O(1)
	if _, exists := c.TrustedProxies.Load(ip); exists {
		return true
	}

	// Check pre-parsed CIDR ranges (avoids re-parsing on every request)
	c.trustedCIDRMu.RLock()
	defer c.trustedCIDRMu.RUnlock()
	for _, cidr := range c.trustedCIDRs {
		if cidr.Contains(parsedIP) {
			return true
		}
	}

	return false
}

// rebuildTrustedCIDRCache pre-parses all CIDR entries from the trusted proxy list
// so IsTrustedProxy doesn't need to re-parse them on every request.
func (c *Controller) rebuildTrustedCIDRCache() {
	var cidrs []*net.IPNet
	c.TrustedProxies.Range(func(key, value any) bool {
		proxy, ok := value.(TrustedProxy)
		if !ok {
			return true
		}
		if strings.Contains(proxy.IP, "/") {
			_, cidr, err := net.ParseCIDR(proxy.IP)
			if err == nil {
				cidrs = append(cidrs, cidr)
			}
		}
		return true
	})
	c.trustedCIDRMu.Lock()
	c.trustedCIDRs = cidrs
	c.trustedCIDRMu.Unlock()
}

// TrustedProxyExists checks if a trusted proxy entry exists by its exact IP/CIDR key
func (c *Controller) TrustedProxyExists(ip string) bool {
	_, exists := c.TrustedProxies.Load(ip)
	return exists
}

// Add a trusted proxy by IP
func (c *Controller) AddTrustedProxy(ip string, desc string) bool {
	_, exists := c.TrustedProxies.Load(ip)
	if !exists {
		c.TrustedProxies.Store(ip, TrustedProxy{IP: ip, Desc: desc})
		c.rebuildTrustedCIDRCache()
	}
	return !exists
}

// Remove a trusted proxy by IP
func (c *Controller) RemoveTrustedProxy(ip string) bool {
	_, exists := c.TrustedProxies.Load(ip)
	if exists {
		c.TrustedProxies.Delete(ip)
		c.rebuildTrustedCIDRCache()
	}
	return exists
}

// List all trusted proxies
func (c *Controller) ListTrustedProxies() []TrustedProxy {
	var proxies []TrustedProxy
	c.TrustedProxies.Range(func(key, value any) bool {
		proxy, ok := value.(TrustedProxy)
		if ok {
			proxies = append(proxies, proxy)
		}
		return true
	})
	return proxies
}

// Load trusted proxies from file
func (c *Controller) LoadTrustedProxies() error {
	trustedProxies := []TrustedProxy{}

	if !utils.FileExists(c.Options.TrustedProxiesFile) {
		// Load default trusted proxies from embedded CSV and create the config file
		defaultProxies := loadDefaultTrustedProxiesFromCSV()
		data, err := json.MarshalIndent(defaultProxies, "", "  ")
		if err != nil {
			return err
		}
		err = os.WriteFile(c.Options.TrustedProxiesFile, data, 0775)
		if err != nil {
			return err
		}
		// Load into memory
		for _, proxy := range defaultProxies {
			c.TrustedProxies.Store(proxy.IP, proxy)
		}
		c.rebuildTrustedCIDRCache()
		return nil
	}

	//Load from file
	data, err := os.ReadFile(c.Options.TrustedProxiesFile)
	if err != nil {
		return err
	}

	err = json.Unmarshal(data, &trustedProxies)
	if err != nil {
		return err
	}

	// Load into memory
	for _, proxy := range trustedProxies {
		c.TrustedProxies.Store(proxy.IP, proxy)
	}
	c.rebuildTrustedCIDRCache()

	return nil
}

// GetDefaultTrustedProxies returns the built-in default trusted proxy list
// parsed from the embedded CSV, without modifying the running configuration.
func (c *Controller) GetDefaultTrustedProxies() []TrustedProxy {
	return loadDefaultTrustedProxiesFromCSV()
}

// loadDefaultTrustedProxiesFromCSV parses the embedded CSV and returns TrustedProxy slice
func loadDefaultTrustedProxiesFromCSV() []TrustedProxy {
	var proxies []TrustedProxy
	scanner := bufio.NewScanner(strings.NewReader(defaultTrustedProxiesCSV))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		proxies = append(proxies, TrustedProxy{
			IP:   line,
			Desc: "Cloudflare",
		})
	}
	return proxies
}

// Save trusted proxies to file
func (c *Controller) SaveTrustedProxies() error {
	trustedProxies := c.ListTrustedProxies()
	data, err := json.MarshalIndent(trustedProxies, "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(c.Options.TrustedProxiesFile, data, 0775)
	return err
}

// cloudflareRanges are the addresses Cloudflare connects from. Not taken from the trusted proxy
// list, as the administrator can add other proxies to that
var cloudflareRanges = parseDefaultTrustedRanges()

func parseDefaultTrustedRanges() []*net.IPNet {
	ranges := []*net.IPNet{}
	for _, proxy := range loadDefaultTrustedProxiesFromCSV() {
		if _, cidr, err := net.ParseCIDR(proxy.IP); err == nil {
			ranges = append(ranges, cidr)
		}
	}
	return ranges
}

func isCloudflare(ip string) bool {
	parsedIP := net.ParseIP(ip)
	return slices.ContainsFunc(cloudflareRanges, func(cidr *net.IPNet) bool { return cidr.Contains(parsedIP) })
}

// GetClientIP returns the client IP based on the access rule's trusted proxy config.
// When TrustProxyHeadersOnly is enabled, proxy headers (X-Forwarded-For, X-Real-IP, etc.)
// are only trusted if the direct connection comes from an IP in the trusted proxy list.
func (s *AccessRule) GetClientIP(r *http.Request) string {
	remoteIP := netutils.GetRequesterIPUntrusted(r)
	if s.TrustProxyHeadersOnly && s.parent != nil && s.parent.IsTrustedProxy(remoteIP) {
		return s.parent.forwardedClientIP(r, remoteIP)
	}
	return remoteIP
}

// forwardedClientIP returns the client address that the trusted proxy at proxyIP reports.
// A proxy passes on headers it does not know, so a client can send any of them itself. Only
// what the proxy wrote can be used:
//   - Cloudflare always replaces CF-Connecting-IP
//   - Other proxies append the address they were connected from to X-Forwarded-For. The entries
//     are read from the right, the first one that is not a trusted proxy is the client. All
//     entries before it could be forged
//   - X-Real-IP and similar headers are only used if there is no X-Forwarded-For
func (c *Controller) forwardedClientIP(r *http.Request, proxyIP string) string {
	if isCloudflare(proxyIP) {
		if ip := netutils.NormalizeIP(r.Header.Get("CF-Connecting-IP")); ip != "" {
			return ip
		}
	}

	//Some proxies add their own header line instead of extending the one of the client
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if strings.Trim(forwarded, ", ") == "" {
		return netutils.GetRequesterIP(r)
	}

	clientIP := proxyIP
	entries := strings.Split(forwarded, ",")
	for _, entry := range slices.Backward(entries) {
		ip := netutils.NormalizeIP(entry)
		if ip == "" {
			//Not written by a proxy, so nothing before it can be trusted either
			break
		}
		clientIP = ip
		if !c.IsTrustedProxy(ip) {
			break
		}
	}
	return clientIP
}
