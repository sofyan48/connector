package scanprotect

/*
	scanprotect.go

	Protects all hosts from automated scanners, e.g. AI pentest agents like ARTEX.

	A source is banned for a limited time when it
	- sends the User-Agent of a known scanning agent or internet scanner, or
	- sends an exploit: a path, query, header or body that only an attack uses, see exploitPath
	  and bodyAttack, or
	- uses Connector as an open proxy, or
	- requests files that only scanners ask for, see builtinBaitPaths and nestedBaitPath, or
	- sends many small scripts to a script console to test it, see checkTestScript, or
	- looks for the admin services of several different products, see targetFamilies, or
	- tries many different credentials that are refused (401, 403), or
	- sends attacks to many different places, whatever the answer is, see ObserveAttack, or
	- requests many different paths that fail (4xx)

	The rules follow what attackers did on a honeypot: they first find out which product
	answers, then read its secrets, and then reuse those secrets on the other services.
	A source that is banned again is banned twice as long each time, as most return within a day.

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
	"bytes"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"maps"
	"math/bits"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
)

const (
	maxTrackedSources = 20000 //Upper limit of sources with failed requests to remember
	maxBans           = 20000 //Upper limit of banned sources to remember
	maxFailedPaths    = 1000  //Upper limit of the MaxFailedPaths setting, bounds the memory used per source
	maxCustomBaits    = 200   //Upper limit of the BaitPaths setting
	maxManualBans     = 2000  //Upper limit of bans made by the administrator
	maxAttackProbes   = 1000  //Upper limit of the MaxAttackProbes setting

	maxManualBanMinutes = 5 * 365 * 24 * 60 //Longest ban that is not permanent

	//A source is banned once its failed requests aim at this many different products
	mixedTargetFamilies = 3
	//A source is banned once it sent this many different test scripts to a script console
	maxTestScripts = 5
	//A source is banned once this many different files of nestedBaitPath failed
	maxNestedBaits = 4

	//A repeated ban doubles up to this factor, and is not longer than maxEscalatedBan
	//unless the ban duration of the settings is
	maxBanFactor    = 1 << 10
	maxEscalatedBan = 7 * 24 * time.Hour
	//Time after the end of a ban in which the next ban of the source counts as repeated
	offenceMemory = 7 * 24 * time.Hour

	maxBodyBytes = 8 * 1024 //Inspected part of a request body
	bodyTimeout  = 15 * time.Second
)

// Rules that reject a request, as returned by Check
const (
	RuleBanned      = "Banned client or scanner"
	RuleSecretFile  = "Secret file"
	RuleBodyTimeout = "Body timeout" //The body did not arrive in time, the request cannot be forwarded anymore
)

// User-Agents of ARTEX, its forks and similar agents
var scannerUserAgent = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:artex|artx-|scopeweaver|antifox|cyberstrikeai|hexstrike)|^norma/`)

// User-Agents of internet-wide scanners and exploit tools, as seen on a honeypot that exposed
// fake admin services for a week. General purpose clients such as curl, python-requests or
// Go-http-client sent most of the attacks, but integrations use them too
var internetScannerUserAgent = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:zgrab|masscan|zmap|nmap|l9scan|l9explore|l9tcpid|censysinspect|infrawatch|modatscanner|genomecrawlerd|internetmeasurement|forestengine|flowiqlabsbot|libredtail|rcekit|nemesiis)|^nerva/|^hello, world$|^hello from palo alto networks|\(compatible; odin;`)

// User-Agents of the attack tools that ARTEX and similar agents start. Of these ffuf and
// sqlmap always send their name unless told otherwise, nuclei and httpx only did in older
// versions. python-httpx is a general purpose client and must not match
var attackToolUserAgent = regexp.MustCompile(`(?i)^(?:fuzz faster u fool|sqlmap/|gobuster/|feroxbuster/|wfuzz/|wpscan |(?:nuclei|httpx) - open-source project)|\(nikto/|\(spa-api-recon|^recon-readonly\b`)

// Addresses that report back to the attacker when a server connects to them, which reveals
// blind injections: the callback tokens of ARTEX, and random names below the public servers of
// Interactsh and Burp Suite. Matched in lower case. A page that only names such a service is no match
var callbackAddress = regexp.MustCompile(`\boob[_-][0-9a-f]{32}\b|\b[a-z0-9]{16,}\.(?:oast\.(?:pro|live|site|online|fun|me)|interact\.sh|oastify\.com|burpcollaborator\.net)\b`)

// Character sets of mainframes. ARTEX encodes a form with them to hide an attack from a WAF
var evasionCharset = regexp.MustCompile(`(?i)charset\s*=\s*"?(?:ibm|cp)-?(?:037|500)\b`)

// Header that only tools for bypassing access rules send, to pretend to be a local client
const evasionHeader = "X-Custom-Ip-Authorization"

// Paths that match a secret file at the root of a site and that no client requests by itself. They
// are trap paths even if the request succeeds: single page applications answer every path
// with their start page, so nothing fails there. Git and Subversion clients do request .git and .svn
var alwaysBaitPath = regexp.MustCompile(`^/\.(?:env(?:\.[a-z0-9._-]+)?|aws/credentials|ssh/id_rsa|htpasswd|npmrc|vscode/sftp\.json)$`)

// Paths that only exploits request, matched in lower case. They run commands on routers,
// cameras and debug tools, so the request is rejected before it reaches the upstream and
// the source is banned at once. Paths that an application could use itself are trap paths instead
var exploitPath = regexp.MustCompile(`/eval-stdin\.php$` + //PHPUnit, CVE-2017-9841
	`|^/_ignition/execute-solution$` + //Laravel Ignition, CVE-2021-3129
	`|/(?:boaform|boafrm|goform)/(?:.*/)?form(?:syscmd|ping6?|tracert6?)$` + //Boa and GoAhead routers
	`|/gponform/diag_form$` + //GPON routers, CVE-2018-10561
	`|^/sdk/weblanguage$` + //Hikvision, CVE-2021-36260
	`|^/cgi-bin/luci/;stok=` + //OpenWrt LuCI based routers
	`|^/\$\(pwd\)/` + //Unexpanded shell command of a secrets scanner
	`|[\x{2028}\x{2029}]`) //Code injected with Unicode line separators into ASP.NET cookieless paths

// Queries that only exploits send, matched decoded and in lower case
var exploitQuery = regexp.MustCompile(`think\\app/invokefunction|function=call_user_func_array`) //ThinkPHP, CVE-2018-20062

// Start of a header value that runs a command in bash, CVE-2014-6271 (Shellshock)
var exploitHeader = regexp.MustCompile(`^\(\)\s*\{`)

// What the exploits on the honeypot had in common is the command they sent, whatever the
// product: download a program to a temporary folder and run it, or open a shell to the
// attacker. The patterns need the whole chain, a page that documents one command is no match
var (
	bodyDownload   = regexp.MustCompile(`\b(?:wget|curl|tftp)\s[^\n]{0,200}?(?:(?:https?|ftp)://|\b\d{1,3}(?:\.\d{1,3}){3}\b)`)
	bodyChmod      = regexp.MustCompile(`\bchmod\s+(?:\+x|[0-7]{3,4})\b`)
	bodyTempFolder = regexp.MustCompile(`/tmp\b|/dev/shm\b|/var/tmp\b`)
	bodyPipedShell = regexp.MustCompile(`base64\s+(?:-d|--decode)\s*\|\s*(?:ba)?sh\b|\bnc\s+\S+\s+\d+\s*\|\s*(?:ba)?sh\b|\b(?:ba)?sh\s+-i\s*[>&]+\s*/dev/tcp/`)
	bodySSHKey     = regexp.MustCompile(`ssh-(?:rsa|ed25519)\s+aaaa`)
	bodyPHPCommand = regexp.MustCompile(`\b(?:system|passthru|shell_exec|eval)\s*\(`)
)

// Files with secrets in any folder. With the BlockSecretFiles setting they are never served,
// as reading such a file was the first step of every intrusion on the honeypot
var secretFile = regexp.MustCompile(`(?:^|/)\.(?:env(?:\.[a-z0-9._-]+)?|git(?:/.*)?|svn(?:/.*)?|hg(?:/.*)?|ssh/.*|aws/credentials|docker/config\.json|vscode/sftp\.json|git-credentials|htpasswd|npmrc|pgpass|netrc)$`)

// Files with secrets, and copies of source files that an editor or administrator left, in any folder.
// One that fails can be a file sync, several are a search. Git and Subversion are left out as their clients
// look for their files in several folders
var nestedBaitPath = regexp.MustCompile(`/\.(?:env(?:\.[a-z0-9._-]+)?|ssh/[^/]+|aws/credentials|docker/config\.json|vscode/sftp\.json|git-credentials|htpasswd|npmrc|pgpass|netrc)$` +
	`|\.(?:php|sh|py|conf|ya?ml)(?:\.(?:bak|old|orig|save|swp)|~)$`)

// Paths of the admin interfaces of different products, matched in lower case. An attacker
// first has to find out what answers, so it asks for several of them. A visitor of one
// application does not. Only failed requests count, see ObserveResponse
var targetFamilies = []*regexp.Regexp{
	regexp.MustCompile(`^/(?:scripttext|manage/script|crumbissuer/|whoami/api/|asynchpeople/|jnlpjars/|pluginmanager/|securityrealm/|descriptorbyname/)|^/job/.*/config\.xml$`), //Jenkins
	regexp.MustCompile(`^/(?:v1\.\d+/)?(?:containers|images|exec|swarm|volumes)/|^/(?:v1\.\d+/)?_ping$|^/v2/_catalog$`),                                                         //Docker
	regexp.MustCompile(`^/api/v1/(?:namespaces|pods|secrets|nodes)|^/apis(?:/|$)|^/(?:pods|runningpods|stats/summary)/?$|^/run/`),                                               //Kubernetes
	regexp.MustCompile(`^/v1/(?:sys|auth|secret)/`),                                                                                                    //Vault
	regexp.MustCompile(`^/_(?:cat|cluster|nodes|search|all|aliases|mapping|security)(?:/|$)`),                                                          //Elasticsearch
	regexp.MustCompile(`/(?:phpmyadmin|pma|adminer|phpunit)(?:/|$)|/phpinfo|/adminer\.php$`),                                                           //PHP tools
	regexp.MustCompile(`/wp-(?:admin|login|content|includes|json)|/xmlrpc\.php$`),                                                                      //WordPress
	regexp.MustCompile(`/(?:boaform|boafrm|goform|gponform|cgi-bin|hnap1)/|\.(?:cgi|xgi)$|^/sdk/`),                                                     //Routers and cameras
	regexp.MustCompile(`^/(?:autodiscover|ews|owa|ecp)/|/\+cscoe\+/|\.axd$`),                                                                           //Exchange, ASP.NET, VPN gateways
	regexp.MustCompile(`/actuator(?:/|$)|/jolokia|/manager/(?:html|text)|/solr/|/nacos/|/geoserver/|\.action$|/web-inf/|/meta-inf/`),                   //Java
	regexp.MustCompile(`/_ignition/|/telescope/|/_profiler/|/debug/default/|/storage/logs/|^/server-status$|^/@vite/`),                                 //Debug pages
	regexp.MustCompile(`/\.(?:env|git|svn|aws|ssh|vscode|npmrc|htpasswd|docker)(?:[./]|$)|\.(?:sql|dump|bak|tfstate)(?:\.(?:gz|zip|bz2|xz|zst|7z))?$`), //Secrets and backups
}

// Headers a client sends its credentials in. Cookies are left out, a session that expired
// would look like a new credential for every visitor behind the same address
var credentialHeaders = []string{"Authorization", "Proxy-Authorization", "X-Vault-Token", "X-Api-Key", "X-Auth-Token"}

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

	//Ban a source after this many different credentials that were refused with 401 or 403
	MaxFailedCredentials int
	//Reject requests for files with secrets such as .env or .git/config on all hosts, see secretFile
	BlockSecretFiles bool
	//Check the start of request bodies for commands that download and run a program, see bodyAttack
	InspectBodies bool
	//Ban a source after attacks on this many different places, see ObserveAttack. 0 turns this off
	MaxAttackProbes int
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
	windowEnd   time.Time
	paths       map[uint64]struct{}
	baits       int                 //Number of paths that are bait paths
	nested      int                 //Number of paths that match nestedBaitPath
	families    uint32              //Bit set of the targetFamilies the paths belong to
	credentials map[uint64]struct{} //Different credentials that were refused
	attacks     map[uint64]struct{} //Different places that were attacked
	scripts     map[uint64]struct{} //Different test scripts, see checkScript
}

// offence remembers how often a source was banned
type offence struct {
	count  int
	forget time.Time
}

// Protector tracks the sources of requests. It is safe for concurrent use
type Protector struct {
	onBan func(Detection)
	now   func() time.Time

	changed atomic.Bool //See TakeBansChanged

	mutex    sync.RWMutex
	settings Settings
	exempt   []netip.Prefix
	baits    map[string]bool //BaitPaths of the settings
	failed   map[string]*failures
	bans     map[string]Ban
	offences map[string]offence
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

		MaxFailedCredentials: 50,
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
		offences: map[string]offence{},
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
	if settings.MaxFailedCredentials < 5 || settings.MaxFailedCredentials > 10000 {
		return errors.New("refused credentials before a ban must be between 5 and 10000")
	}
	if settings.MaxAttackProbes != 0 && (settings.MaxAttackProbes < 3 || settings.MaxAttackProbes > maxAttackProbes) {
		return fmt.Errorf("attacked places before a ban must be between 3 and %d, or 0 to turn this off", maxAttackProbes)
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
		p.offences = map[string]offence{}
	}
	p.settings = settings
	p.exempt = exempt
	p.baits = baits
	p.failed = map[string]*failures{}
	return nil
}

// ShouldBlock returns true if the request must be rejected
func (p *Protector) ShouldBlock(r *http.Request, clientIP string) bool {
	return p.Check(r, clientIP, false) != ""
}

// ReadBody returns the start of the request body if the settings ask to inspect it, and puts
// it back for the upstream. setReadDeadline limits the time to wait for the body, optional.
// After a timeout the request cannot be forwarded anymore, see RuleBodyTimeout
func (p *Protector) ReadBody(r *http.Request, setReadDeadline func(time.Time) error) (body []byte, timedOut bool) {
	if p == nil || r.Body == nil || r.Body == http.NoBody || !inspectableBody(r) {
		return nil, false
	}
	p.mutex.RLock()
	inspect := p.settings.Enabled && p.settings.InspectBodies
	p.mutex.RUnlock()
	if !inspect {
		return nil, false
	}

	//Without a deadline a client that stops sending would keep the request open
	hasDeadline := setReadDeadline != nil && setReadDeadline(time.Now().Add(bodyTimeout)) == nil
	original := r.Body
	body, err := io.ReadAll(io.LimitReader(original, maxBodyBytes))
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return nil, true
	}
	if hasDeadline {
		setReadDeadline(time.Time{})
	}
	var rest io.Reader = original
	if err != nil {
		rest = failingReader{err}
	}
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(body), rest), original}
	return body, false
}

// failingReader repeats the error of an interrupted request body
type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

// inspectableBody tells if the body of a request is text of a known length. Waiting for the
// first bytes of anything else could block a stream in both directions, such as gRPC
func inspectableBody(r *http.Request) bool {
	if r.ContentLength <= 0 || r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch {
		return false
	}
	contentType := r.Header.Get("Content-Type")
	if contentType == "" {
		return true
	}
	mediaType, _, _ := mime.ParseMediaType(contentType)
	switch {
	case mediaType == "application/x-www-form-urlencoded", mediaType == "multipart/form-data",
		strings.HasPrefix(mediaType, "text/"),
		mediaType == "application/json", strings.HasSuffix(mediaType, "+json"),
		mediaType == "application/xml", strings.HasSuffix(mediaType, "+xml"):
		return true
	}
	return false
}

// bodyAttack returns what the start of a request body does if it is an attack, empty otherwise
func bodyAttack(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	text := strings.ToLower(string(body))
	if attack := textAttack(text); attack != "" {
		return attack
	}
	//Forms encode the command. JSON and XML do not, decoding would turn their + into a space
	if decoded, err := url.QueryUnescape(text); err == nil && decoded != text {
		return textAttack(decoded)
	}
	return ""
}

func textAttack(text string) string {
	switch {
	case bodyDownload.MatchString(text) && bodyChmod.MatchString(text) && bodyTempFolder.MatchString(text):
		return "downloads a program and runs it"
	case bodyPipedShell.MatchString(text):
		return "pipes data into a shell"
	case strings.Contains(text, "authorized_keys") && strings.Contains(text, ">>") && bodySSHKey.MatchString(text):
		return "adds an SSH key"
	case strings.Contains(text, ":__proto__:then"): //React Server Components, CVE-2025-55182
		return "changes the prototype of a server object"
	case strings.HasPrefix(strings.TrimSpace(text), "<?php") && bodyPHPCommand.MatchString(text):
		return "runs PHP code"
	case callbackAddress.MatchString(text):
		return "contains the callback address of an attack tool"
	}
	return ""
}

// Check returns the rule that rejects the request, or an empty string to let it pass.
// unknownHost tells that the request is for the default site, no host has its name
func (p *Protector) Check(r *http.Request, clientIP string, unknownHost bool) string {
	if p == nil {
		return ""
	}
	p.mutex.RLock()
	enabled, preview, blockSecrets := p.settings.Enabled, p.settings.Preview, p.settings.BlockSecretFiles
	source, bannable, ok := p.sourceOf(clientIP)
	ban, banned := p.activeBan(source)
	p.mutex.RUnlock()
	if ok && banned && ban.Manual {
		return RuleBanned
	}
	if !enabled || !ok {
		return ""
	}

	if !banned {
		rule, reason := detectAttack(r, unknownHost)
		if rule == "" {
			//Not a reason for a ban by itself, the request is counted as a trap path when it is logged
			if blockSecrets && !preview && secretFile.MatchString(strings.ToLower(r.URL.Path)) {
				return RuleSecretFile
			}
			return ""
		}
		if bannable {
			p.ban(source, reason+" on "+truncate(r.Host), Detection{Rule: rule, ClientIP: clientIP, Host: r.Host, Request: r})
		}
	}
	if preview {
		return ""
	}
	return RuleBanned
}

// CheckBody returns the rule that rejects the request because of its body, as returned by
// ReadBody, or of a script in its query, or an empty string to let it pass. Call it for requests that passed Check
func (p *Protector) CheckBody(r *http.Request, clientIP string, body []byte) string {
	if p == nil {
		return ""
	}
	attack, sent := bodyAttack(body), "body"
	verdict, script := exploits.InspectScriptConsole(r, body)
	if attack == "" && verdict == exploits.ScriptAttack {
		attack, sent = "reads accounts or secrets of the server", "script"
	}
	if attack == "" {
		if verdict == exploits.ScriptTest {
			return p.checkTestScript(r, clientIP, script)
		}
		return ""
	}
	p.mutex.RLock()
	enabled, preview := p.settings.Enabled, p.settings.Preview
	source, bannable, ok := p.sourceOf(clientIP)
	p.mutex.RUnlock()
	if !enabled || !ok {
		return ""
	}
	if bannable {
		p.ban(source, fmt.Sprintf("exploit attempt, the %s sent to %q %s on %s", sent, truncate(r.URL.Path), attack, truncate(r.Host)),
			Detection{Rule: "Exploit attempt", ClientIP: clientIP, Host: r.Host, Request: r})
	}
	if preview {
		return ""
	}
	return RuleBanned
}

// checkTestScript counts the different scripts of a source that only test if a script console runs
// them, and rejects the request once there are too many. They succeed, so no other rule notices them
func (p *Protector) checkTestScript(r *http.Request, clientIP string, script string) string {
	p.mutex.Lock()
	source, bannable, ok := p.sourceOf(clientIP)
	preview := p.settings.Preview
	if _, banned := p.activeBan(source); !p.settings.Enabled || !ok || !bannable || banned {
		p.mutex.Unlock()
		return ""
	}
	entry := p.trackedFailures(source)
	if entry.scripts == nil {
		entry.scripts = map[uint64]struct{}{}
	}
	entry.scripts[maphash.String(p.seed, script)] = struct{}{}
	count := len(entry.scripts)
	p.mutex.Unlock()

	if count < maxTestScripts {
		return ""
	}
	p.ban(source, fmt.Sprintf("%d different test scripts sent to a script console, last to %q on %s", count, truncate(r.URL.Path), truncate(r.Host)),
		Detection{Rule: "Script console probes", ClientIP: clientIP, Host: r.Host, Request: r})
	if preview {
		return ""
	}
	return RuleBanned
}

// detectAttack checks a request for what no visitor sends. One such request is enough for a ban
func detectAttack(r *http.Request, unknownHost bool) (rule string, reason string) {
	userAgent := r.UserAgent()
	if scannerUserAgent.MatchString(userAgent) || internetScannerUserAgent.MatchString(userAgent) || attackToolUserAgent.MatchString(userAgent) {
		return "Scanner User-Agent", fmt.Sprintf("scanner User-Agent %q", truncate(userAgent))
	}

	//Connector is not a forward proxy. Scanners test this to hide behind the address of the server
	if r.Method == http.MethodConnect {
		return "Proxy probe", fmt.Sprintf("tried to use the server as a proxy to %q", truncate(r.Host))
	}
	if unknownHost && r.URL.Scheme != "" && r.URL.Host != "" {
		return "Proxy probe", fmt.Sprintf("tried to use the server as a proxy to %q", truncate(r.URL.Host))
	}

	if exploitPath.MatchString(strings.ToLower(r.URL.Path)) {
		return "Exploit attempt", fmt.Sprintf("exploit attempt %q", truncate(r.URL.Path))
	}
	if _, sensitive := exploits.PathTraversal(r); sensitive {
		return "Exploit attempt", fmt.Sprintf("path traversal %q", truncate(r.URL.Path))
	}
	if query := r.URL.RawQuery; query != "" {
		if decoded, err := url.QueryUnescape(query); err == nil {
			query = decoded
		}
		query = strings.ToLower(query)
		if exploitQuery.MatchString(query) {
			return "Exploit attempt", fmt.Sprintf("exploit attempt in the query of %q", truncate(r.URL.Path))
		}
		if callbackAddress.MatchString(query) {
			return "Attack tool", fmt.Sprintf("callback address of an attack tool in the query of %q", truncate(r.URL.Path))
		}
	}
	if callbackAddress.MatchString(strings.ToLower(r.URL.Path)) {
		return "Attack tool", "callback address of an attack tool in the path"
	}
	for name, values := range r.Header {
		for _, value := range values {
			if exploitHeader.MatchString(value) {
				return "Exploit attempt", fmt.Sprintf("exploit attempt in the %s header", truncate(name))
			}
			//A visitor can come from any page, so the Referer is not under its control
			if name != "Referer" && callbackAddress.MatchString(strings.ToLower(value)) {
				return "Attack tool", fmt.Sprintf("callback address of an attack tool in the %s header", truncate(name))
			}
		}
	}
	if len(r.Header[evasionHeader]) > 0 {
		return "Filter evasion", fmt.Sprintf("tried to bypass an access rule with the %s header", evasionHeader)
	}
	if evasionCharset.MatchString(r.Header.Get("Content-Type")) {
		return "Filter evasion", "hid the request body from a WAF with a mainframe character set"
	}
	return "", ""
}

// trackedFailures returns the entry of a source in the current window. The mutex must be held
func (p *Protector) trackedFailures(source string) *failures {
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
	return entry
}

// ObserveAttack counts a request with an attack signature and bans its source once it attacked too
// many different places. An agent that tests an application sends its attacks to pages that exist, so
// these requests do not fail. probe identifies what was attacked and how: the same probe counts
// once, or a visitor whose text looks like an attack would be banned for saving it repeatedly
func (p *Protector) ObserveAttack(r *http.Request, host string, clientIP string, probe string) {
	if p == nil || probe == "" {
		return
	}
	p.mutex.Lock()
	source, bannable, ok := p.sourceOf(clientIP)
	limit, window := p.settings.MaxAttackProbes, p.settings.WindowSeconds
	if !p.settings.Enabled || limit == 0 || !ok || !bannable {
		p.mutex.Unlock()
		return
	}
	if _, banned := p.activeBan(source); banned {
		p.mutex.Unlock()
		return
	}
	entry := p.trackedFailures(source)
	if entry.attacks == nil {
		entry.attacks = map[uint64]struct{}{}
	}
	entry.attacks[maphash.String(p.seed, host+"\n"+probe)] = struct{}{}
	count := len(entry.attacks)
	p.mutex.Unlock()

	if count >= limit {
		p.ban(source, fmt.Sprintf("%d different attacks within %d seconds, last on %q of %s", count, window, truncate(r.URL.Path), truncate(host)),
			Detection{Rule: "Attack probes", ClientIP: clientIP, Host: host, Request: r})
	}
}

// ObserveResponse counts the failed requests of a source and bans it once there are too many.
// host is given separately, as forwarding a request clears its Host
func (p *Protector) ObserveResponse(r *http.Request, host string, clientIP string, statusCode int) {
	if p == nil {
		return
	}
	servedBait := statusCode >= 200 && statusCode < 400 && alwaysBaitPath.MatchString(strings.ToLower(r.URL.Path))
	if !servedBait && (statusCode < 400 || statusCode > 499) ||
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

	entry := p.trackedFailures(source)
	//One credential that is refused again and again is a client with an expired token.
	//Many different ones are guesses, also when they all go to the same path
	guessed := false
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		if credential := credentialOf(r); credential != "" {
			if entry.credentials == nil {
				entry.credentials = map[uint64]struct{}{}
			}
			entry.credentials[maphash.String(p.seed, credential)] = struct{}{}
			guessed = len(entry.credentials) >= p.settings.MaxFailedCredentials
		}
	}

	//The query is left out, a broken page can repeat one path with changing parameters
	key := maphash.String(p.seed, host+r.URL.Path)
	if _, known := entry.paths[key]; !known {
		entry.paths[key] = struct{}{}
		path := strings.ToLower(r.URL.Path)
		hiddenTraversal, _ := exploits.PathTraversal(r)
		if servedBait || hiddenTraversal || builtinBaitPaths[path] || p.baits[path] || p.settings.BlockSecretFiles && secretFile.MatchString(path) {
			entry.baits++
		}
		if nestedBaitPath.MatchString(path) {
			entry.nested++
		}
		for family, pattern := range targetFamilies {
			if pattern.MatchString(path) {
				entry.families |= 1 << family
				break
			}
		}
	}
	count := len(entry.paths)
	baited := entry.baits >= p.settings.MaxBaitPaths || entry.nested >= maxNestedBaits
	mixed := bits.OnesCount32(entry.families) >= mixedTargetFamilies
	exceeded := count >= p.settings.MaxFailedPaths
	window := p.settings.WindowSeconds
	credentials := len(entry.credentials)
	p.mutex.Unlock()

	switch {
	case baited:
		p.ban(source, fmt.Sprintf("requested trap paths, last %q on %s", truncate(r.URL.Path), truncate(host)),
			Detection{Rule: "Trap paths", ClientIP: clientIP, Host: host, Request: r})
	case guessed:
		p.ban(source, fmt.Sprintf("%d different credentials refused within %d seconds, last on %s", credentials, window, truncate(host)),
			Detection{Rule: "Credential guessing", ClientIP: clientIP, Host: host, Request: r})
	case mixed:
		p.ban(source, fmt.Sprintf("looked for %d different products, last %q on %s", mixedTargetFamilies, truncate(r.URL.Path), truncate(host)),
			Detection{Rule: "Mixed targets", ClientIP: clientIP, Host: host, Request: r})
	case exceeded:
		p.ban(source, fmt.Sprintf("%d different failed paths within %d seconds, last on %s", count, window, truncate(host)),
			Detection{Rule: "Failed paths", ClientIP: clientIP, Host: host, Request: r})
	}
}

// credentialOf returns the credentials a request was sent with, empty if it has none
func credentialOf(r *http.Request) string {
	var credential strings.Builder
	for _, name := range credentialHeaders {
		if value := r.Header.Get(name); value != "" {
			credential.WriteString(name)
			credential.WriteString(value)
		}
	}
	return credential.String()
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
	//A ban that had to be lifted was a mistake, it must not make the next one longer
	delete(p.offences, source)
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

// RestoreBans adds the bans saved before a restart. Automatic ones only apply while the
// protection is on, so the settings have to be set before
func (p *Protector) RestoreBans(bans []Ban) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	now := p.now()
	for _, ban := range bans[:min(len(bans), maxBans)] {
		if (ban.Manual || p.settings.Enabled) && ban.Source != "" && ban.isActive(now) {
			p.bans[ban.Source] = ban
		}
	}
}

// TakeBansChanged returns true if an automatic ban was added since the last call
func (p *Protector) TakeBansChanged() bool {
	return p.changed.Swap(false)
}

// BanAttacker bans a client because another check is sure that it attacks, like a scanner.
// Returns if the client is banned now, which it is not if the protection is off or in preview
func (p *Protector) BanAttacker(reason string, detection Detection) bool {
	if p == nil {
		return false
	}
	p.mutex.RLock()
	source, bannable, ok := p.sourceOf(detection.ClientIP)
	p.mutex.RUnlock()
	if !ok || !bannable {
		return false
	}
	p.ban(source, reason, detection)
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	_, banned := p.activeBan(source)
	return banned && p.settings.Enabled && !p.settings.Preview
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

	//Most scanners return within a day, each ban of the same source is twice as long as the one before
	duration := time.Duration(p.settings.BanMinutes) * time.Minute
	previous := p.offences[source]
	if !now.Before(previous.forget) {
		previous = offence{}
	}
	if previous.count > 0 {
		longest := max(duration, maxEscalatedBan)
		duration = min(duration*time.Duration(min(1<<previous.count, maxBanFactor)), longest)
		reason = fmt.Sprintf("%s (ban %d of this client)", reason, previous.count+1)
	}
	if _, known := p.offences[source]; !known && len(p.offences) >= maxBans {
		p.dropOffences(now)
	}
	p.offences[source] = offence{count: min(previous.count+1, 30), forget: now.Add(duration + offenceMemory)}

	detection.Ban = Ban{Source: source, Reason: reason, Expires: now.Add(duration)}
	detection.Preview = p.settings.Preview
	p.bans[source] = detection.Ban
	p.changed.Store(true)
	outcome := "Banned"
	if p.settings.Preview {
		outcome = "Preview: would ban"
	}
	detection.Message = fmt.Sprintf("%s %s for %d minutes: %s", outcome, source, int(duration/time.Minute), reason)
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

// dropOffences makes room for new offences like dropFailures, the mutex must be held
func (p *Protector) dropOffences(now time.Time) {
	for source, entry := range p.offences {
		if !now.Before(entry.forget) {
			delete(p.offences, source)
		}
	}
	for source := range p.offences {
		if len(p.offences) <= maxBans*9/10 {
			return
		}
		delete(p.offences, source)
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
