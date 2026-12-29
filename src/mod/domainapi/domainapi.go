package domainapi

/*
	domainapi.go

	API for other programs to serve the domains of their customers. Each domain gets
	its own proxy host, and a certificate once its DNS records point to this node.

	Only domains created here can be changed here, and only the upstreams chosen by
	the administrator can be used. A leaked token does not give access to other hosts.
*/

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/apitoken"
	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/info/logger"
	"github.com/sofyan48/connector/mod/netutils"
	"golang.org/x/net/idna"
	"golang.org/x/time/rate"
)

const (
	dbTable      = "domainapi"
	domainPrefix = "domain/" //Database keys of the domains
	logTitle     = "domain-api"
	maxDomains   = 5000
	maxListItems = 20 //Upstreams and DNS targets

	requestsPerSecond = 10
	requestBurst      = 50
)

var (
	ErrConflict = errors.New("domain is already used by another proxy host or redirect")
	ErrNotFound = errors.New("domain not found")
	errLimit    = fmt.Errorf("at most %d domains are allowed", maxDomains)
)

// inputError is caused by the request, its text is shown to the client
type inputError struct{ error }

func inputErrorf(format string, args ...any) error {
	return inputError{fmt.Errorf(format, args...)}
}

// Settings are changed by the administrator
type Settings struct {
	Enabled   bool
	Upstreams []string //Allowed upstreams, e.g. http://10.0.0.5:3000. The first is the default
	Targets   []string //Public IP addresses or hostnames of this node, the domains must resolve to them
	Redirects bool     //Tokens may redirect domains to any address
}

// Certificate is the validity of the certificate served for a domain
type Certificate struct {
	NotBefore time.Time
	NotAfter  time.Time
}

// renewAt leaves a third of the lifetime for renewing it
func (c Certificate) renewAt() time.Time {
	return c.NotAfter.Add(-c.NotAfter.Sub(c.NotBefore) / 3)
}

// Backend changes the proxy hosts and certificates
type Backend interface {
	//Upstream returns the upstream of the host if it was created by SetHost
	Upstream(domain string) (upstream string, exists bool)
	//SetHost creates the host or changes its upstream. It returns ErrConflict if
	//another host already serves the domain
	SetHost(domain string, upstream string) error
	//RemoveHost does nothing if the host does not exist or was not created by SetHost
	RemoveHost(domain string) error

	//Certificate returns the certificate that is served for the domain, if it is valid
	Certificate(domain string) (Certificate, bool)
	//CertificateFileExists returns whether ObtainCertificate would replace a file
	CertificateFileExists(domain string) bool
	ObtainCertificate(domain string) error
	RemoveCertificate(domain string) error

	//Redirects returns the redirects created by SetRedirect
	Redirects() []Redirect
	//SetRedirect creates or replaces a redirect. It returns ErrConflict if a host or
	//redirect that was not created here already serves the domain
	SetRedirect(redirect Redirect) error
	//RemoveRedirect does nothing if the redirect does not exist or was not created by SetRedirect
	RemoveRedirect(domain string) error

	//Problem returns why certificates cannot be obtained at the moment
	Problem() error
}

type Options struct {
	Database *database.Database
	Logger   *logger.Logger
	Backend  Backend
}

type Manager struct {
	options Options
	tokens  *apitoken.Store
	handler http.Handler
	now     func() time.Time
	lookup  func(ctx context.Context, host string) ([]netip.Addr, error)
	orders  *rate.Limiter //Let's Encrypt allows 300 new orders in 3 hours

	hostMutex sync.Mutex //Held while hosts change. Lock it before mutex
	mutex     sync.Mutex
	settings  Settings
	domains   map[string]*record
	busy      map[string]bool //Domains that are being checked or issued
	checking  int             //Number of running checks

	checks     sync.WaitGroup
	wake       chan struct{} //Wakes up the checks
	wakeIssuer chan struct{}
	stop       chan struct{}
	closeOnce  sync.Once
}

// New loads the settings, tokens and domains. Call Start to obtain certificates
func New(options Options) *Manager {
	db := options.Database
	db.NewTable(dbTable)
	m := &Manager{
		options: options,
		now:     time.Now,
		lookup: func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		},
		orders:     rate.NewLimiter(rate.Every(orderInterval), orderBurst),
		domains:    map[string]*record{},
		busy:       map[string]bool{},
		wake:       make(chan struct{}, 1),
		wakeIssuer: make(chan struct{}, 1),
		stop:       make(chan struct{}),
	}
	if db.KeyExists(dbTable, "settings") {
		if err := db.Read(dbTable, "settings", &m.settings); err != nil {
			m.log("Unable to load the settings, the API is off", err)
			m.settings = Settings{}
		}
	}
	tokens := []apitoken.Token{}
	if db.KeyExists(dbTable, "tokens") {
		if err := db.Read(dbTable, "tokens", &tokens); err != nil {
			m.log("Unable to load the tokens", err)
			tokens = nil
		}
	}
	m.tokens = apitoken.New(tokens, apitoken.Options{
		Prefix: "cdom_",
		Rate:   requestsPerSecond,
		Burst:  requestBurst,
		Save:   func(tokens []apitoken.Token) error { return db.Write(dbTable, "tokens", tokens) },
	})

	m.handler = m.newHandler()

	entries, err := db.ListTable(dbTable)
	if err != nil {
		m.log("Unable to load the domains", err)
	}
	for _, entry := range entries {
		domain, ok := strings.CutPrefix(string(entry[0]), domainPrefix)
		if !ok {
			continue
		}
		loaded := &record{}
		if err := db.Read(dbTable, domainPrefix+domain, loaded); err != nil {
			m.log("Unable to load the domain "+domain, err)
			continue
		}
		m.domains[domain] = loaded
	}
	return m
}

func (m *Manager) log(message string, err error) {
	m.options.Logger.PrintAndLog(logTitle, message, err)
}

func (m *Manager) Settings() Settings {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	settings := m.settings
	//Never null in JSON
	settings.Upstreams = append([]string{}, settings.Upstreams...)
	settings.Targets = append([]string{}, settings.Targets...)
	return settings
}

func (m *Manager) SetSettings(settings Settings) error {
	if len(settings.Upstreams) > maxListItems || len(settings.Targets) > maxListItems {
		return fmt.Errorf("at most %d upstreams and DNS targets are allowed", maxListItems)
	}
	upstreams, targets := []string{}, []string{}
	for _, upstream := range settings.Upstreams {
		normalized, err := normalizeUpstream(upstream)
		if err != nil {
			return err
		}
		if !slices.Contains(upstreams, normalized) {
			upstreams = append(upstreams, normalized)
		}
	}
	for _, target := range settings.Targets {
		target = strings.TrimSpace(target)
		if ip, err := netip.ParseAddr(target); err == nil {
			target = ip.Unmap().String()
		} else if target, err = normalizeDomain(target); err != nil {
			return fmt.Errorf("invalid DNS target: %w", err)
		}
		if !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	if settings.Enabled && (len(upstreams) == 0 || len(targets) == 0) {
		return errors.New("add at least one upstream and one DNS target first")
	}
	settings.Upstreams, settings.Targets = upstreams, targets

	m.mutex.Lock()
	defer m.mutex.Unlock()
	if err := m.options.Database.Write(dbTable, "settings", settings); err != nil {
		return err
	}
	m.settings = settings
	return nil
}

func (m *Manager) Tokens() []apitoken.Info {
	return m.tokens.List()
}

func (m *Manager) CreateToken(name string, days int) (string, error) {
	secret, err := m.tokens.Create(name, days)
	if err == nil {
		m.log(fmt.Sprintf("Token %q created", strings.TrimSpace(name)), nil)
	}
	return secret, err
}

func (m *Manager) RevokeToken(id string) error {
	name, err := m.tokens.Revoke(id)
	if name != "" {
		m.log(fmt.Sprintf("Token %q revoked", name), nil)
	}
	return err
}

// normalizeDomain returns the lowercase ASCII form of a full domain name
func normalizeDomain(domain string) (string, error) {
	invalid := func(reason string) (string, error) {
		return "", inputErrorf("invalid domain: %s", reason)
	}
	ascii, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if err != nil {
		return invalid("not a valid hostname")
	}
	ascii, err = netutils.NormalizeDomain(ascii)
	if err != nil {
		return invalid("not a valid hostname")
	}
	if strings.Contains(ascii, "*") {
		return invalid("wildcards are not allowed")
	}
	_, last, found := cutLast(ascii, ".")
	if !found {
		return invalid("the full name with its top level domain is needed")
	}
	if strings.Trim(last, "0123456789") == "" {
		return invalid("IP addresses are not allowed")
	}
	return ascii, nil
}

func cutLast(s string, separator string) (before string, after string, found bool) {
	if i := strings.LastIndex(s, separator); i >= 0 {
		return s[:i], s[i+len(separator):], true
	}
	return s, "", false
}

// normalizeUpstream returns scheme://host:port, or without the port if none was given
func normalizeUpstream(upstream string) (string, error) {
	invalid := inputErrorf("invalid upstream %q, use the form http://10.0.0.5:3000", upstream)
	upstream = strings.TrimSpace(upstream)
	if !strings.Contains(upstream, "://") {
		upstream = "http://" + upstream
	}
	parsed, err := url.Parse(upstream)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" ||
		parsed.User != nil || strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", invalid
	}
	if port := parsed.Port(); port != "" {
		if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
			return "", invalid
		}
	}
	return parsed.Scheme + "://" + strings.ToLower(parsed.Host), nil
}

// Set creates a domain or changes its upstream. Without upstream a new domain gets
// the default one, an existing domain keeps its own. If the domain failed or waits
// for its DNS records it is checked again.
func (m *Manager) Set(domain string, upstream string) (view Domain, created bool, err error) {
	domain, err = normalizeDomain(domain)
	if err != nil {
		return Domain{}, false, err
	}
	settings := m.Settings()
	if slices.Contains(settings.Targets, domain) {
		return Domain{}, false, ErrConflict
	}
	if upstream != "" {
		if upstream, err = normalizeUpstream(upstream); err != nil {
			return Domain{}, false, err
		}
		if !slices.Contains(settings.Upstreams, upstream) {
			return Domain{}, false, inputErrorf("upstream %s is not in the list of allowed upstreams", upstream)
		}
	}

	m.hostMutex.Lock()
	defer m.hostMutex.Unlock()
	m.mutex.Lock()
	_, known := m.domains[domain]
	full := len(m.domains) >= maxDomains
	m.mutex.Unlock()
	if !known && full {
		return Domain{}, false, errLimit
	}

	current, exists := m.options.Backend.Upstream(domain)
	if upstream == "" {
		upstream = current
		if !exists {
			if len(settings.Upstreams) == 0 {
				return Domain{}, false, inputErrorf("no upstream is configured")
			}
			upstream = settings.Upstreams[0]
		}
	}
	if !exists || upstream != current {
		if err := m.options.Backend.SetHost(domain, upstream); err != nil {
			return Domain{}, false, err
		}
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()
	now := m.now()
	d := m.domains[domain]
	if d == nil {
		d = &record{Created: now, Status: StatusWaitingDNS, Since: now, NextCheck: now}
	} else {
		d.requestCheck(now)
	}
	if err := m.saveLocked(domain, d); err != nil {
		if !known {
			m.options.Backend.RemoveHost(domain)
		}
		return Domain{}, false, err
	}
	m.domains[domain] = d
	signal(m.wake)
	return m.viewLocked(domain, d), !known, nil
}

// Remove deletes the host and the certificate if it was obtained for this domain
func (m *Manager) Remove(domain string) error {
	domain, err := normalizeDomain(domain)
	if err != nil {
		return err
	}
	m.hostMutex.Lock()
	defer m.hostMutex.Unlock()
	m.mutex.Lock()
	d := m.domains[domain]
	m.mutex.Unlock()
	if d == nil {
		return ErrNotFound
	}
	if err := m.options.Backend.RemoveHost(domain); err != nil {
		return err
	}

	m.mutex.Lock()
	err = m.options.Database.Delete(dbTable, domainPrefix+domain)
	if err == nil {
		delete(m.domains, domain) //A running order notices this and removes its certificate
	}
	ownCertificate := d.OwnCertificate
	m.mutex.Unlock()
	if err != nil {
		return err
	}
	if ownCertificate {
		if err := m.options.Backend.RemoveCertificate(domain); err != nil {
			m.log("Unable to remove the certificate of "+domain, err)
		}
	}
	return nil
}

// Get returns one domain
func (m *Manager) Get(domain string) (Domain, error) {
	domain, err := normalizeDomain(domain)
	if err != nil {
		return Domain{}, err
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	d := m.domains[domain]
	if d == nil {
		return Domain{}, ErrNotFound
	}
	return m.viewLocked(domain, d), nil
}

// List returns all domains sorted by name
func (m *Manager) List() []Domain {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	list := make([]Domain, 0, len(m.domains))
	for domain, d := range m.domains {
		list = append(list, m.viewLocked(domain, d))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Domain < list[j].Domain })
	return list
}

func (m *Manager) saveLocked(domain string, d *record) error {
	return m.options.Database.Write(dbTable, domainPrefix+domain, d)
}
