package domainapi

/*
	worker.go

	Waits for the DNS records of the domains, then obtains and renews their
	certificates. The checks run in parallel, so domains with slow DNS servers do
	not hold up the others. Domains that pass are queued for the issuer, which
	orders one certificate at a time within the limits of the certificate authority.
*/

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	StatusWaitingDNS = "waiting_dns" //The DNS records do not point to this node yet
	StatusIssuing    = "issuing"     //The certificate is being obtained, or it is tried again later
	StatusActive     = "active"
	StatusFailed     = "failed" //Given up. PUT the domain to try again

	idleInterval   = time.Minute
	activeInterval = 12 * time.Hour
	lookupTimeout  = 5 * time.Second

	dnsFastInterval = time.Minute //In the first hour
	dnsSlowInterval = 10 * time.Minute
	dnsMaxWait      = 7 * 24 * time.Hour
	minCheckPause   = 10 * time.Second //Between checks requested by the client
	maxChecks       = 32               //At the same time

	//Let's Encrypt allows 5 failed validations of a hostname per hour
	minOrderPause = 15 * time.Minute
	maxOrderPause = 12 * time.Hour
	maxFailures   = 8

	orderInterval = 40 * time.Second
	orderBurst    = 20
)

// record is what is stored about a domain. The host itself is stored with the other hosts
type record struct {
	Created        time.Time
	Status         string
	Error          string
	Since          time.Time //When it started to wait for the DNS records
	NextCheck      time.Time //Zero if it failed
	LastCheck      time.Time
	LastOrder      time.Time
	Failures       int  //Failed orders in a row
	OwnCertificate bool //The certificate files belong to this domain and are removed with it
	Expires        time.Time

	queued time.Time //When it was queued for the issuer. Not stored, it is checked again after a restart
}

// requestCheck is called when the client sends the domain again
func (d *record) requestCheck(now time.Time) {
	if !d.queued.IsZero() {
		return //Already passed, the issuer checks it again before the order
	}
	earliest := now
	switch d.Status {
	case StatusFailed:
		d.Status, d.Error, d.Since, d.Failures = StatusWaitingDNS, "", now, 0
		if next := d.LastOrder.Add(minOrderPause); next.After(earliest) {
			earliest = next
		}
	case StatusWaitingDNS, StatusIssuing:
		if d.Status == StatusIssuing && now.Before(d.LastOrder.Add(minOrderPause)) || d.Failures > 0 {
			return //An order is running or failed, only the pause decides when to try again
		}
		if next := d.LastCheck.Add(minCheckPause); next.After(earliest) {
			earliest = next
		}
	default:
		return
	}
	if d.NextCheck.IsZero() || earliest.Before(d.NextCheck) {
		d.NextCheck = earliest
	}
}

// Domain is the state of a domain as shown to the client
type Domain struct {
	Domain             string     `json:"domain"`
	Upstream           string     `json:"upstream"`
	Status             string     `json:"status"`
	Error              string     `json:"error,omitempty"`
	DNSTargets         []string   `json:"dns_targets"` //The DNS records must point to these
	CertificateExpires *time.Time `json:"certificate_expires,omitempty"`
	NextCheck          *time.Time `json:"next_check,omitempty"`
	Created            time.Time  `json:"created"`
}

func (m *Manager) viewLocked(domain string, d *record) Domain {
	optional := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		t = t.UTC().Truncate(time.Second)
		return &t
	}
	view := Domain{
		Domain:             domain,
		Status:             d.Status,
		Error:              d.Error,
		DNSTargets:         append([]string{}, m.settings.Targets...),
		CertificateExpires: optional(d.Expires),
		NextCheck:          optional(d.NextCheck),
		Created:            d.Created.UTC().Truncate(time.Second),
	}
	if !d.queued.IsZero() {
		view.NextCheck = nil
	}
	upstream, exists := m.options.Backend.Upstream(domain)
	view.Upstream = upstream
	if !exists {
		view.Status, view.NextCheck = StatusFailed, nil
		view.Error = "the proxy host was removed or replaced in the management interface"
	}
	return view
}

// Start runs the checks and the issuer until Close is called. They also renew the
// certificates while the API is off
func (m *Manager) Start() {
	go m.repeat(m.wake, func() time.Duration {
		_, wait := m.startChecks()
		return wait
	})
	go m.repeat(m.wakeIssuer, m.issueQueued)
}

// repeat calls work again after the time it returns, or earlier if it is woken up
func (m *Manager) repeat(wake <-chan struct{}, work func() time.Duration) {
	for {
		timer := time.NewTimer(work())
		select {
		case <-m.stop:
			timer.Stop()
			return
		case <-wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (m *Manager) Close() {
	m.closeOnce.Do(func() { close(m.stop) })
}

// signal wakes up a loop, or lets it run once more if it is busy
func signal(wake chan<- struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// startChecks starts the checks that are due, as far as the limit allows. It returns their
// number and how long to wait for the next one. A check that ends wakes up the loop
func (m *Manager) startChecks() (started int, wait time.Duration) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	type dueCheck struct {
		domain string
		*record
	}
	now := m.now()
	due := []dueCheck{}
	wait = idleInterval
	for domain, d := range m.domains {
		if d.NextCheck.IsZero() || !d.queued.IsZero() || m.busy[domain] {
			continue
		}
		if d.NextCheck.After(now) {
			wait = min(wait, d.NextCheck.Sub(now))
			continue
		}
		due = append(due, dueCheck{domain, d})
	}
	if free := maxChecks - m.checking; len(due) > free {
		//New domains first, they should not wait for the ones that keep failing
		slices.SortFunc(due, func(a, b dueCheck) int {
			if isNew := a.LastCheck.IsZero(); isNew != b.LastCheck.IsZero() {
				if isNew {
					return -1
				}
				return 1
			}
			return a.NextCheck.Compare(b.NextCheck)
		})
		due = due[:free]
	}

	for _, check := range due {
		m.busy[check.domain] = true
		m.checking++
		m.checks.Add(1)
		go func() {
			defer m.checks.Done()
			m.check(check.domain)
			m.mutex.Lock()
			delete(m.busy, check.domain)
			m.checking--
			m.mutex.Unlock()
			signal(m.wake)
			signal(m.wakeIssuer)
		}()
	}
	return len(due), max(wait, time.Second)
}

// issueQueued orders the certificates of the queued domains, the longest waiting first. It
// returns how long to wait once the queue is empty or the order limit is reached
func (m *Manager) issueQueued() time.Duration {
	for {
		select {
		case <-m.stop:
			return idleInterval
		default:
		}
		if missing := 1 - m.orders.TokensAt(m.now()); missing > 0 {
			return max(time.Duration(missing*float64(orderInterval)), time.Second)
		}

		m.mutex.Lock()
		next := ""
		for domain, d := range m.domains {
			if !d.queued.IsZero() && !m.busy[domain] && (next == "" || d.queued.Before(m.domains[next].queued)) {
				next = domain
			}
		}
		if next == "" {
			m.mutex.Unlock()
			return idleInterval
		}
		m.domains[next].queued = time.Time{}
		m.busy[next] = true //Also keeps the checks away if it is removed and added again meanwhile
		m.mutex.Unlock()

		m.issue(next)

		m.mutex.Lock()
		delete(m.busy, next)
		m.mutex.Unlock()
		signal(m.wake)
	}
}

// update changes the record of a domain unless it was removed meanwhile
func (m *Manager) update(domain string, change func(d *record, now time.Time)) bool {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	d := m.domains[domain]
	if d == nil {
		return false
	}
	previous := *d
	change(d, m.now())
	//The time of a check alone is not worth a write, which would hold up the other checks.
	//After a restart the domain is only checked earlier
	changed := *d
	changed.LastCheck, changed.NextCheck, changed.queued = previous.LastCheck, previous.NextCheck, previous.queued
	if changed != previous {
		if err := m.saveLocked(domain, d); err != nil {
			m.log("Unable to save the state of "+domain, err)
		}
	}
	if d.Status != previous.Status || d.Error != previous.Error {
		message := domain + " is " + d.Status
		if d.Error != "" {
			message += ": " + d.Error
		}
		m.log(message, nil)
	}
	return true
}

// check queues the domain for the issuer if it needs a certificate and can get one
func (m *Manager) check(domain string) {
	needed, valid := m.needsOrder(domain)
	if !needed {
		return
	}
	m.update(domain, func(d *record, now time.Time) {
		if !valid {
			d.Status, d.Error = StatusIssuing, ""
		}
		d.LastCheck, d.queued = now, now
	})
}

// needsOrder returns whether a certificate should be ordered now, and whether the current
// one is still valid. Otherwise it updates the state and sets the time of the next check
func (m *Manager) needsOrder(domain string) (needed bool, valid bool) {
	backend := m.options.Backend
	if _, exists := backend.Upstream(domain); !exists {
		m.update(domain, func(d *record, now time.Time) { d.NextCheck = now.Add(dnsSlowInterval) })
		return false, false
	}

	certificate, valid := backend.Certificate(domain)
	m.mutex.Lock()
	d := m.domains[domain]
	if d == nil {
		m.mutex.Unlock()
		return false, valid
	}
	own, now := d.OwnCertificate, m.now()
	m.mutex.Unlock()

	//Other certificates, such as a wildcard, are not renewed here
	if valid && (!own || now.Before(certificate.renewAt())) {
		m.update(domain, func(d *record, now time.Time) { d.activate(certificate, now) })
		return false, valid
	}

	//postpone keeps a domain active as long as its certificate is valid
	postpone := func(status string, reason error, interval time.Duration) {
		m.update(domain, func(d *record, now time.Time) {
			d.LastCheck = now
			d.Error = reason.Error()
			d.NextCheck = now.Add(interval)
			if valid {
				d.Status = StatusActive
				return
			}
			if status == StatusWaitingDNS && d.Status != StatusWaitingDNS {
				d.Since = now
			}
			d.Status = status
		})
	}

	if err := backend.Problem(); err != nil {
		postpone(StatusIssuing, fmt.Errorf("certificates cannot be obtained: %w", err), dnsFastInterval)
		return false, valid
	}
	if err := m.checkDNS(domain); err != nil {
		interval := dnsFastInterval
		m.mutex.Lock()
		waited := time.Duration(0)
		if d.Status == StatusWaitingDNS {
			waited = now.Sub(d.Since)
		}
		m.mutex.Unlock()
		if waited > time.Hour || valid {
			interval = dnsSlowInterval
		}
		postpone(StatusWaitingDNS, err, interval)
		if waited > dnsMaxWait {
			m.update(domain, func(d *record, now time.Time) { d.Status, d.NextCheck = StatusFailed, time.Time{} })
		}
		return false, valid
	}
	if !own && backend.CertificateFileExists(domain) {
		//Uploaded by the administrator, never replace it
		postpone(StatusIssuing, errors.New("a certificate with the name of this domain exists, but it is not valid"), activeInterval)
		return false, valid
	}
	return true, valid
}

// issue orders the certificate of a queued domain
func (m *Manager) issue(domain string) {
	//It may have been in the queue for days, and a failed order counts against the limits
	needed, valid := m.needsOrder(domain)
	if !needed {
		return
	}
	backend := m.options.Backend
	m.orders.AllowN(m.now(), 1) //Only used here, issueQueued made sure that it is allowed

	if !m.update(domain, func(d *record, now time.Time) {
		if !valid {
			d.Status, d.Error = StatusIssuing, ""
		}
		d.OwnCertificate = true
		d.LastCheck, d.LastOrder = now, now
		d.NextCheck = now.Add(minOrderPause) //In case Connector stops before the order is complete
	}) {
		return
	}
	certificate := Certificate{}
	err := backend.ObtainCertificate(domain)
	if err == nil {
		if certificate, valid = backend.Certificate(domain); !valid {
			err = errors.New("the new certificate is not used for this domain")
		}
	}
	if !m.update(domain, func(d *record, now time.Time) {
		d.OwnCertificate = true //Also if the domain was removed and created again
		if err == nil {
			d.activate(certificate, now)
			return
		}
		d.Error = "unable to obtain the certificate: " + err.Error()
		d.Failures++
		d.NextCheck = now.Add(orderPause(d.Failures))
		if valid {
			d.Status = StatusActive
		} else if d.Failures >= maxFailures {
			d.Status, d.NextCheck = StatusFailed, time.Time{}
		} else {
			d.Status = StatusIssuing
		}
	}) {
		//Removed while the order was running
		if err := backend.RemoveCertificate(domain); err != nil {
			m.log("Unable to remove the certificate of "+domain, err)
		}
	}
}

func (d *record) activate(certificate Certificate, now time.Time) {
	d.Status, d.Error, d.Failures = StatusActive, "", 0
	d.Expires = certificate.NotAfter
	d.LastCheck, d.NextCheck = now, now.Add(activeInterval)
	//Certificates may have a short lifetime
	next := certificate.NotAfter
	if d.OwnCertificate {
		next = certificate.renewAt()
	}
	if next.Before(d.NextCheck) {
		d.NextCheck = next
	}
}

func orderPause(failures int) time.Duration {
	pause := minOrderPause
	for i := 1; i < failures && pause < maxOrderPause; i++ {
		pause *= 2
	}
	return min(pause, maxOrderPause)
}

// checkDNS returns an error unless all addresses of the domain belong to this node.
// The certificate authority may use any of them.
func (m *Manager) checkDNS(domain string) error {
	resolve := func(host string) ([]netip.Addr, error) {
		ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
		defer cancel()
		addresses, err := m.lookup(ctx, host)
		for i := range addresses {
			addresses[i] = addresses[i].Unmap()
		}
		return addresses, err
	}

	addresses, err := resolve(domain)
	if err != nil || len(addresses) == 0 {
		return errors.New("the domain has no DNS records yet")
	}
	expected := []netip.Addr{}
	for _, target := range m.Settings().Targets {
		if ip, err := netip.ParseAddr(target); err == nil {
			expected = append(expected, ip)
			continue
		}
		resolved, err := resolve(target)
		if err != nil {
			m.log("Unable to resolve the DNS target "+target, err)
		}
		expected = append(expected, resolved...)
	}
	wrong := []string{}
	for _, address := range addresses {
		if !slices.Contains(expected, address) && !slices.Contains(wrong, address.String()) {
			wrong = append(wrong, address.String())
		}
	}
	if len(wrong) > 0 {
		sort.Strings(wrong)
		return fmt.Errorf("the domain points to %s, which is not this server", strings.Join(wrong, ", "))
	}
	return nil
}
