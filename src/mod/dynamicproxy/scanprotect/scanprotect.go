package scanprotect

/*
	scanprotect.go

	Protects all hosts from automated scanners, e.g. AI pentest agents like ARTEX.

	A source is banned for a limited time when it
	- sends the User-Agent of a known scanning agent or internet scanner, or
	- requests a path that only an exploit uses, see exploitPath, or
	- requests files that only scanners ask for, see builtinBaitPaths, or
	- requests many different paths that fail (4xx)

	The behavior is the important part. Recent ARTEX builds pick a random browser
	User-Agent, so the name of the tool only reveals older or unmodified builds.

	An AI agent is slow: it sends 1 to 14 requests and then waits about 30 seconds
	for its model. The time window has to be several minutes long to notice this.

	Scans that use a new IP address for every request cannot be found this way.

	References:
	https://unit42.paloaltonetworks.com/artex-and-ai-powered-red-teaming-tools/
	https://www.vulncheck.com/blog/hunting-for-artex
	https://www.elastic.co/guide/en/security/current/potential-agentic-offensive-frameworks-user-agent.html
	https://github.com/RuoJi6/ARTEX/blob/main/HTTP_USER_AGENT.md
*/

import (
	"errors"
	"fmt"
	"hash/maphash"
	"maps"
	"net/http"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxTrackedSources = 20000 //Upper limit of sources with failed requests to remember
	maxBans           = 20000 //Upper limit of banned sources to remember
	maxFailedPaths    = 1000  //Upper limit of the MaxFailedPaths setting, bounds the memory used per source
	maxCustomBaits    = 200   //Upper limit of the BaitPaths setting
	maxManualBans     = 2000  //Upper limit of bans made by the administrator

	maxManualBanMinutes = 5 * 365 * 24 * 60 //Longest ban that is not permanent
)

// User-Agents of ARTEX, its forks and similar agents
var scannerUserAgent = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:artex|artx-|scopeweaver|antifox|cyberstrikeai|hexstrike)|^norma/`)

// User-Agents of internet-wide scanners and exploit tools, as seen on a honeypot that exposed
// fake admin services for a week. General purpose clients such as curl, python-requests or
// Go-http-client sent most of the attacks, but integrations use them too
var internetScannerUserAgent = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:zgrab|masscan|zmap|nmap|l9scan|l9explore|l9tcpid|censysinspect|infrawatch|modatscanner|genomecrawlerd|internetmeasurement|forestengine|flowiqlabsbot|libredtail|rcekit|nemesiis)|^nerva/|^hello, world$|^hello from palo alto networks|\(compatible; odin;`)

// Paths that only exploits request, matched in lower case. They run commands on routers,
// cameras and debug tools, so the request is rejected before it reaches the upstream and
// the source is banned at once. Paths that an application could use itself are trap paths instead
var exploitPath = regexp.MustCompile(`/eval-stdin\.php$` + //PHPUnit, CVE-2017-9841
	`|^/_ignition/execute-solution$` + //Laravel Ignition, CVE-2021-3129
	`|/(?:boaform|boafrm|goform)/(?:.*/)?form(?:syscmd|ping6?|tracert6?)$` + //Boa and GoAhead routers
	`|/gponform/diag_form$` + //GPON routers, CVE-2018-10561
	`|^/sdk/weblanguage$` + //Hikvision, CVE-2021-36260
	`|^/cgi-bin/luci/;stok=` + //OpenWrt LuCI based routers
	`|^/\$\(pwd\)/`) //Unexpanded shell command of a secrets scanner

// Files with secrets that scanners look for at the root of a site. No page links to them.
// Paths that normal clients can request are left out, e.g. wp-login.php (bookmarks),
// .DS_Store (Finder) or .js.map (browser developer tools)
var builtinBaitPaths = map[string]bool{
	"/.git":              true,
	"/.git/":             true,
	"/.svn":              true,
	"/.svn/":             true,
	"/.htaccess":         true,
	"/.git/config":       true,
	"/.git/head":         true,
	"/.git/index":        true,
	"/.svn/entries":      true,
	"/.svn/wc.db":        true,
	"/.env":              true,
	"/.env.backup":       true,
	"/.env.bak":          true,
	"/.env.dev":          true,
	"/.env.development":  true,
	"/.env.dist":         true,
	"/.env.example":      true,
	"/.env.local":        true,
	"/.env.old":          true,
	"/.env.prod":         true,
	"/.env.production":   true,
	"/.env.save":         true,
	"/.env.staging":      true,
	"/.env.test":         true,
	"/env.bak":           true,
	"/.aws/credentials":  true,
	"/.npmrc":            true,
	"/.vscode/sftp.json": true,
	"/.ssh/id_rsa":       true,
	"/.htpasswd":         true,
	"/wp-config.php.bak": true,
	"/wp-config.php.old": true,
	"/backup.sql":        true,
	"/database.sql":      true,
	"/db.sql":            true,
	"/dump.sql":          true,
	"/phpinfo.php":       true,
	"/phpinfo":           true,
	"/info.php":          true,
	"/_profiler/phpinfo": true,
	"/actuator/env":      true,
	"/actuator/heapdump": true,

	//Debug pages and configuration files
	"/@vite/env":                 true,
	"/debug/default/view":        true,
	"/telescope/requests":        true,
	"/trace.axd":                 true,
	"/server-status":             true,
	"/storage/logs/laravel.log":  true,
	"/docker-compose.yml":        true,
	"/docker-compose.yaml":       true,
	"/terraform.tfstate":         true,
	"/secrets.json":              true,
	"/secrets.yml":               true,
	"/___proxy_subdomain_cpanel": true,

	//APIs of admin services. They only fail on hosts that are not such a service
	"/containers/json":                    true, //Docker
	"/images/json":                        true,
	"/v2/_catalog":                        true, //Container registry
	"/_cat/indices":                       true, //Elasticsearch
	"/_cluster/health":                    true,
	"/v1/sys/mounts":                      true, //Vault
	"/scripttext":                         true, //Jenkins script console
	"/crumbissuer/api/json":               true,
	"/developmentserver/metadatauploader": true, //SAP NetWeaver, CVE-2025-31324
}

// Settings of the scan protection, shared by all hosts
type Settings struct {
	Enabled        bool
	Preview        bool     //Only log what would be banned
	MaxFailedPaths int      //Ban a source after this many different failed paths
	WindowSeconds  int      //Time window for MaxFailedPaths
	BanMinutes     int      //Duration of a ban
	MaxBaitPaths   int      //Ban a source after this many different failed bait paths
	BaitPaths      []string //Bait paths in addition to the built-in ones, matched exactly but in any letter case
	ExemptIPs      []string //IP addresses or CIDR ranges that are never checked
}

// Ban is a source that is currently banned
type Ban struct {
	Source  string //IPv4 address or IPv6 /64 prefix
	Reason  string
	Expires time.Time //Zero if the ban is permanent
	Manual  bool      //Made by the administrator, so it does not depend on the settings
}

func (b Ban) isActive(now time.Time) bool {
	return b.Expires.IsZero() || now.Before(b.Expires)
}

// Detection describes a new ban and the request that caused it
type Detection struct {
	Ban
	Preview  bool   //The ban is not enforced
	Message  string //For the log
	Rule     string //The check that found the source
	ClientIP string
	Host     string
	Request  *http.Request
}

// failures are the different paths that failed for a source in the current window
type failures struct {
	windowEnd time.Time
	paths     map[uint64]struct{}
	baits     int //Number of paths that are bait paths
}

// Protector tracks the sources of requests. It is safe for concurrent use
type Protector struct {
	onBan func(Detection)
	now   func() time.Time

	mutex    sync.RWMutex
	settings Settings
	exempt   []netip.Prefix
	baits    map[string]bool //BaitPaths of the settings
	failed   map[string]*failures
	bans     map[string]Ban
	seed     maphash.Seed
}

// DefaultSettings returns the settings of a new installation, the protection is off
func DefaultSettings() Settings {
	return Settings{
		MaxFailedPaths: 20,
		WindowSeconds:  600,
		BanMinutes:     60,
		MaxBaitPaths:   2,
		BaitPaths:      []string{},
		ExemptIPs:      []string{},
	}
}

// New creates a Protector with the default settings. onBan is optional and called once for each ban
func New(onBan func(Detection)) *Protector {
	return &Protector{
		onBan:    onBan,
		now:      time.Now,
		settings: DefaultSettings(),
		failed:   map[string]*failures{},
		bans:     map[string]Ban{},
		seed:     maphash.MakeSeed(),
	}
}

// Settings returns the current settings
func (p *Protector) Settings() Settings {
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	return p.settings
}

// SetSettings validates and applies the settings. Automatic bans are removed if the
// protection is turned off or switched from or to preview
func (p *Protector) SetSettings(settings Settings) error {
	if settings.MaxFailedPaths < 5 || settings.MaxFailedPaths > maxFailedPaths {
		return fmt.Errorf("failed paths must be between 5 and %d", maxFailedPaths)
	}
	if settings.WindowSeconds < 1 || settings.WindowSeconds > 3600 {
		return errors.New("time window must be between 1 and 3600 seconds")
	}
	if settings.BanMinutes < 1 || settings.BanMinutes > 43200 {
		return errors.New("ban duration must be between 1 and 43200 minutes")
	}
	exempt := []netip.Prefix{}
	exemptIPs := []string{}
	for _, value := range settings.ExemptIPs {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		prefix, err := parsePrefix(value)
		if err != nil {
			return fmt.Errorf("invalid IP address or CIDR range %q", value)
		}
		exempt = append(exempt, prefix)
		exemptIPs = append(exemptIPs, value)
	}
	settings.ExemptIPs = exemptIPs

	if settings.MaxBaitPaths < 1 || settings.MaxBaitPaths > 100 {
		return errors.New("trap paths before a ban must be between 1 and 100")
	}
	baits := map[string]bool{}
	baitPaths := []string{}
	for _, value := range settings.BaitPaths {
		bait, err := parseBaitPath(value)
		if err != nil {
			return err
		}
		if bait != "" && !baits[bait] && !builtinBaitPaths[bait] {
			baits[bait] = true
			baitPaths = append(baitPaths, bait)
		}
	}
	if len(baitPaths) > maxCustomBaits {
		return fmt.Errorf("at most %d trap paths can be added", maxCustomBaits)
	}
	settings.BaitPaths = baitPaths

	p.mutex.Lock()
	defer p.mutex.Unlock()
	if !settings.Enabled || settings.Preview != p.settings.Preview {
		maps.DeleteFunc(p.bans, func(_ string, ban Ban) bool { return !ban.Manual })
	}
	p.settings = settings
	p.exempt = exempt
	p.baits = baits
	p.failed = map[string]*failures{}
	return nil
}

// ShouldBlock returns true if the request must be rejected
func (p *Protector) ShouldBlock(r *http.Request, clientIP string) bool {
	if p == nil {
		return false
	}
	p.mutex.RLock()
	enabled, preview := p.settings.Enabled, p.settings.Preview
	source, bannable, ok := p.sourceOf(clientIP)
	ban, banned := p.activeBan(source)
	p.mutex.RUnlock()
	if ok && banned && ban.Manual {
		return true
	}
	if !enabled || !ok {
		return false
	}

	if !banned {
		var rule, reason string
		userAgent := r.UserAgent()
		switch {
		case scannerUserAgent.MatchString(userAgent) || internetScannerUserAgent.MatchString(userAgent):
			rule = "Scanner User-Agent"
			reason = fmt.Sprintf("scanner User-Agent %q on %s", truncate(userAgent), truncate(r.Host))
		case exploitPath.MatchString(strings.ToLower(r.URL.Path)):
			rule = "Exploit attempt"
			reason = fmt.Sprintf("exploit attempt %q on %s", truncate(r.URL.Path), truncate(r.Host))
		default:
			return false
		}
		if bannable {
			p.ban(source, reason, Detection{Rule: rule, ClientIP: clientIP, Host: r.Host, Request: r})
		}
	}
	return !preview
}

// ObserveResponse counts the failed requests of a source and bans it once there are too many.
// host is given separately, as forwarding a request clears its Host
func (p *Protector) ObserveResponse(r *http.Request, host string, clientIP string, statusCode int) {
	if p == nil {
		return
	}
	if statusCode < 400 || statusCode > 499 ||
		statusCode == http.StatusRequestTimeout || statusCode == http.StatusTooManyRequests || statusCode == 499 {
		//Slow or impatient clients are not scanners
		return
	}

	p.mutex.Lock()
	source, bannable, ok := p.sourceOf(clientIP)
	if !p.settings.Enabled || !ok || !bannable {
		p.mutex.Unlock()
		return
	}
	if _, banned := p.activeBan(source); banned {
		p.mutex.Unlock()
		return
	}

	now := p.now()
	entry := p.failed[source]
	if entry == nil || !now.Before(entry.windowEnd) {
		if entry == nil && len(p.failed) >= maxTrackedSources {
			p.dropFailures(now)
		}
		entry = &failures{
			windowEnd: now.Add(time.Duration(p.settings.WindowSeconds) * time.Second),
			paths:     map[uint64]struct{}{},
		}
		p.failed[source] = entry
	}
	//The query is left out, a broken page can repeat one path with changing parameters
	key := maphash.String(p.seed, host+r.URL.Path)
	if _, known := entry.paths[key]; !known {
		entry.paths[key] = struct{}{}
		if path := strings.ToLower(r.URL.Path); builtinBaitPaths[path] || p.baits[path] {
			entry.baits++
		}
	}
	count := len(entry.paths)
	baited := entry.baits >= p.settings.MaxBaitPaths
	exceeded := count >= p.settings.MaxFailedPaths
	window := p.settings.WindowSeconds
	p.mutex.Unlock()

	if baited {
		p.ban(source, fmt.Sprintf("requested trap paths, last %q on %s", truncate(r.URL.Path), truncate(host)),
			Detection{Rule: "Trap paths", ClientIP: clientIP, Host: host, Request: r})
	} else if exceeded {
		p.ban(source, fmt.Sprintf("%d different failed paths within %d seconds, last on %s", count, window, truncate(host)),
			Detection{Rule: "Failed paths", ClientIP: clientIP, Host: host, Request: r})
	}
}

// Bans returns the current bans, the latest to expire first. In preview only the manual ones are enforced
func (p *Protector) Bans() []Ban {
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	now := p.now()
	bans := []Ban{}
	for _, ban := range p.bans {
		if ban.isActive(now) {
			bans = append(bans, ban)
		}
	}
	sort.Slice(bans, func(i, j int) bool {
		if permanent := bans[i].Expires.IsZero(); permanent != bans[j].Expires.IsZero() {
			return permanent
		}
		if !bans[i].Expires.Equal(bans[j].Expires) {
			return bans[i].Expires.After(bans[j].Expires)
		}
		return bans[i].Source < bans[j].Source
	})
	return bans
}

// Unban lifts the ban of a source as listed by Bans. Return false if it is not banned
func (p *Protector) Unban(source string) bool {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	_, banned := p.activeBan(source)
	delete(p.bans, source)
	return banned
}

// banTarget returns what to ban to block a client, or why that is not possible. The mutex must be held
func (p *Protector) banTarget(clientIP string) (source string, err error) {
	source, bannable, ok := p.sourceOf(clientIP)
	if !ok {
		return "", errors.New("this address is invalid or exempt in the scan protection settings")
	}
	if !bannable {
		return "", errors.New("private addresses cannot be banned, they are often shared by many clients")
	}
	return source, nil
}

// BanState tells if a client is blocked now, and if not, why BanClient would fail
func (p *Protector) BanState(clientIP string) (banned bool, problem error) {
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	source, err := p.banTarget(clientIP)
	if err != nil {
		return false, err
	}
	ban, banned := p.activeBan(source)
	return banned && (ban.Manual || p.settings.Enabled && !p.settings.Preview), nil
}

// BanClient bans a client on request of the administrator, also while the protection is off. It
// replaces a current ban. The ban is permanent if minutes is 0. clientIP can be the source of a ban
func (p *Protector) BanClient(clientIP string, minutes int, reason string) (Ban, error) {
	if minutes < 0 || minutes > maxManualBanMinutes {
		return Ban{}, fmt.Errorf("ban duration must be between 1 and %d minutes, or 0 for a permanent ban", maxManualBanMinutes)
	}
	reason = truncate(strings.TrimSpace(reason))
	if reason == "" {
		reason = "banned manually"
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	source, err := p.banTarget(strings.TrimSuffix(strings.TrimSpace(clientIP), "/64"))
	if err != nil {
		return Ban{}, err
	}
	now := p.now()
	if current, banned := p.activeBan(source); (!banned || !current.Manual) && p.countManual(now) >= maxManualBans {
		return Ban{}, fmt.Errorf("at most %d clients can be banned manually, use an access rule for more", maxManualBans)
	}
	if len(p.bans) >= maxBans {
		p.dropBans(now)
	}
	delete(p.failed, source)
	ban := Ban{Source: source, Reason: reason, Manual: true}
	if minutes > 0 {
		ban.Expires = now.Add(time.Duration(minutes) * time.Minute)
	}
	p.bans[source] = ban
	return ban, nil
}

// countManual must be called with the mutex held
func (p *Protector) countManual(now time.Time) (count int) {
	for _, ban := range p.bans {
		if ban.Manual && ban.isActive(now) {
			count++
		}
	}
	return count
}

// RestoreBans adds bans of the administrator that were saved before a restart
func (p *Protector) RestoreBans(bans []Ban) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	now := p.now()
	for _, ban := range bans[:min(len(bans), maxManualBans)] {
		if ban.Manual && ban.Source != "" && ban.isActive(now) {
			p.bans[ban.Source] = ban
		}
	}
}

func (p *Protector) ban(source string, reason string, detection Detection) {
	p.mutex.Lock()
	if _, banned := p.activeBan(source); banned || !p.settings.Enabled {
		//Banned by a concurrent request, or turned off in the meantime
		p.mutex.Unlock()
		return
	}
	now := p.now()
	if len(p.bans) >= maxBans {
		p.dropBans(now)
	}
	delete(p.failed, source)
	detection.Ban = Ban{Source: source, Reason: reason, Expires: now.Add(time.Duration(p.settings.BanMinutes) * time.Minute)}
	detection.Preview = p.settings.Preview
	p.bans[source] = detection.Ban
	outcome := "Banned"
	if p.settings.Preview {
		outcome = "Preview: would ban"
	}
	detection.Message = fmt.Sprintf("%s %s for %d minutes: %s", outcome, source, p.settings.BanMinutes, reason)
	p.mutex.Unlock()

	if p.onBan != nil {
		p.onBan(detection)
	}
}

// activeBan must be called with the mutex held
func (p *Protector) activeBan(source string) (Ban, bool) {
	ban, ok := p.bans[source]
	return ban, ok && ban.isActive(p.now())
}

// dropFailures makes room for new sources, the mutex must be held.
// It frees a part of the table at once, as going through all entries is slow
func (p *Protector) dropFailures(now time.Time) {
	for source, entry := range p.failed {
		if !now.Before(entry.windowEnd) {
			delete(p.failed, source)
		}
	}
	for source := range p.failed {
		if len(p.failed) <= maxTrackedSources*9/10 {
			return
		}
		delete(p.failed, source)
	}
}

// dropBans makes room for new bans like dropFailures, the mutex must be held
func (p *Protector) dropBans(now time.Time) {
	for source, ban := range p.bans {
		if !ban.isActive(now) {
			delete(p.bans, source)
		}
	}
	for source, ban := range p.bans {
		if len(p.bans) <= maxBans*9/10 {
			return
		}
		if !ban.Manual {
			delete(p.bans, source)
		}
	}
}

// sourceOf returns the key a client is tracked by. ok is false if the client is exempt or unknown.
// Private addresses are not bannable: they are often a gateway or proxy that many clients share,
// e.g. the bridge address of Docker. The mutex must be held
func (p *Protector) sourceOf(clientIP string) (source string, bannable bool, ok bool) {
	addr, err := netip.ParseAddr(clientIP)
	if err != nil {
		return "", false, false
	}
	addr = addr.Unmap().WithZone("")
	for _, prefix := range p.exempt {
		if prefix.Contains(addr) {
			return "", false, false
		}
	}
	bannable = !addr.IsPrivate() && !addr.IsLoopback() && !addr.IsLinkLocalUnicast()
	if addr.Is6() {
		//A single client usually has a whole /64 at its disposal
		prefix, _ := addr.Prefix(64)
		return prefix.String(), bannable, true
	}
	return addr.String(), bannable, true
}

// BuiltinBaitPaths returns the bait paths that always apply, sorted
func BuiltinBaitPaths() []string {
	paths := make([]string, 0, len(builtinBaitPaths))
	for path := range builtinBaitPaths {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// parseBaitPath normalizes a path given by the user. Empty lines result in an empty path
func parseBaitPath(value string) (string, error) {
	path := strings.ToLower(strings.TrimSpace(value))
	if path == "" {
		return "", nil
	}
	if strings.Contains(path, "://") || strings.ContainsAny(path, "?#*") {
		return "", fmt.Errorf("invalid trap path %q: give only the path, without host, query or wildcard", value)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if path == "/" {
		return "", errors.New("the home page cannot be a trap path")
	}
	if len(path) > 256 {
		return "", errors.New("trap paths cannot be longer than 256 characters")
	}
	return path, nil
}

func parsePrefix(value string) (netip.Prefix, error) {
	if !strings.Contains(value, "/") {
		addr, err := netip.ParseAddr(value)
		if err != nil {
			return netip.Prefix{}, err
		}
		addr = addr.Unmap().WithZone("")
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		return netip.Prefix{}, err
	}
	if prefix.Addr().Is4In6() {
		return netip.Prefix{}, errors.New("use the IPv4 notation")
	}
	return prefix.Masked(), nil
}

// truncate limits client supplied text in log messages
func truncate(text string) string {
	if len(text) > 100 {
		return strings.ToValidUTF8(text[:100], "") + "..."
	}
	return text
}
