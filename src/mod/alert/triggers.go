package alert

/*
	triggers.go

	Decides if something that happened is worth an alert. The same problem is only
	reported again after a pause, otherwise the administrator learns to ignore alerts.
*/

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
)

const (
	//Several hosts or a changed config can check the same target twice at once
	minCheckGap = 5 * time.Second

	//The renewal is tried once a day by default
	renewalPause = 20 * time.Hour

	certificateScanInterval = 6 * time.Hour

	maxLoginTimes       = 1000 //Upper limit of failed logins to remember
	maxLoginSources     = 5    //Upper limit of addresses in one alert
	maxKnownSources     = 100  //Upper limit of addresses of successful logins to remember
	maxListedDetections = 5    //Upper limit of banned clients in one alert
	maxErrorLen         = 300
)

// certificateDays are the remaining days at which an expiring certificate is reported
var certificateDays = []int{0, 1, 3, 7, 14}

type upstreamState struct {
	failures    int
	lastFailure time.Time
	reported    bool
	lastReport  time.Time
}

// ObserveUpstream handles the result of an uptime check. statusCode is 0 if the upstream
// could not be reached. Other codes than 5xx prove that it works, even if the checked
// path does not exist or requires a login
func (m *Manager) ObserveUpstream(name string, url string, statusCode int) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	key := name + " " + url
	state := m.upstreams[key]
	if !m.wants(TypeUpstream) {
		delete(m.upstreams, key)
		return
	}
	now := m.now()

	if statusCode != 0 && statusCode < 500 {
		if state == nil {
			return
		}
		if state.reported {
			m.send(Alert{
				Type:    TypeUpstream,
				Status:  StatusResolved,
				Title:   "Upstream is back online: " + name,
				Message: url + " answers again.",
			})
		}
		state.failures = 0
		state.reported = false
		if now.Sub(state.lastReport) >= m.settings.cooldown() {
			delete(m.upstreams, key)
		}
		return
	}

	if state == nil {
		state = &upstreamState{}
		m.upstreams[key] = state
	}
	if now.Sub(state.lastFailure) < minCheckGap {
		return
	}
	state.failures++
	state.lastFailure = now
	if state.reported || state.failures < m.settings.UpstreamFailures ||
		(!state.lastReport.IsZero() && now.Sub(state.lastReport) < m.settings.cooldown()) {
		//An unstable upstream is reported after the pause if it is still down
		return
	}
	state.reported = true
	state.lastReport = now
	reason := "cannot be reached"
	if statusCode != 0 {
		reason = fmt.Sprintf("answers with status %d", statusCode)
	}
	m.send(Alert{
		Type:    TypeUpstream,
		Status:  StatusProblem,
		Title:   "Upstream is down: " + name,
		Message: fmt.Sprintf("%s %s, %d checks in a row failed.", url, reason, state.failures),
	})
}

// Certificate is a certificate in the certificate store
type Certificate struct {
	Name      string
	NotBefore time.Time
	NotAfter  time.Time
}

// certificateState remembers what was reported, also after a restart
type certificateState struct {
	NotAfter time.Time
	Days     int
}

// RenewalFailed reports that a certificate could not be renewed
func (m *Manager) RenewalFailed(name string, domains []string, reason error) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	now := m.now()
	last, known := m.renewals[name]
	if !m.wants(TypeCertificate) || (known && now.Sub(last) < renewalPause) {
		return
	}
	m.renewals[name] = now
	message := "Domains: " + shorten(strings.Join(domains, ", "))
	if reason != nil {
		message += "\nReason: " + shorten(reason.Error())
	}
	m.send(Alert{
		Type:    TypeCertificate,
		Status:  StatusProblem,
		Title:   "Certificate renewal failed: " + name,
		Message: message,
	})
}

// checkCertificates reports certificates that expire soon, once for each step of certificateDays
func (m *Manager) checkCertificates(certificates []Certificate) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if !m.wants(TypeCertificate) {
		return
	}
	now := m.now()
	states := map[string]certificateState{}
	changed := false
	for _, certificate := range certificates {
		previous, known := m.certificates[certificate.Name]
		if known && !previous.NotAfter.Equal(certificate.NotAfter) {
			//Renewed
			known = false
		}
		if known {
			states[certificate.Name] = previous
		}

		left := certificate.NotAfter.Sub(now)
		lifetime := certificate.NotAfter.Sub(certificate.NotBefore)
		for _, days := range certificateDays {
			step := time.Duration(days) * 24 * time.Hour
			if left > step {
				continue
			}
			if step > lifetime/3 {
				//Normal for a short-lived certificate, these are renewed late
				break
			}
			if known && previous.Days <= days {
				break
			}
			states[certificate.Name] = certificateState{certificate.NotAfter, days}
			changed = true
			title := "Certificate expires soon: "
			message := fmt.Sprintf("It expires in %.1f days, on %s.", left.Hours()/24, certificate.NotAfter.UTC().Format("2006-01-02 15:04 MST"))
			if left <= 0 {
				title = "Certificate has expired: "
				message = fmt.Sprintf("It expired on %s.", certificate.NotAfter.UTC().Format("2006-01-02 15:04 MST"))
			}
			m.send(Alert{
				Type:    TypeCertificate,
				Status:  StatusProblem,
				Title:   title + certificate.Name,
				Message: message,
			})
			break
		}
	}
	if changed || len(states) != len(m.certificates) {
		m.certificates = states
		m.save("certificates", states)
	}
}

// tick does the regular work, it is called every minute
func (m *Manager) tick() {
	m.mutex.Lock()
	m.reportDetections()
	now := m.now()
	scan := m.wants(TypeCertificate) && !now.Before(m.nextScan) && m.options.Certificates != nil
	if scan {
		m.nextScan = now.Add(certificateScanInterval)
	}
	m.mutex.Unlock()
	if scan {
		//Reads files, so do not hold the lock
		m.checkCertificates(m.options.Certificates())
	}
}

// summary collects detections, so an attack does not cause an alert for each request
type summary struct {
	lastReport time.Time
	count      int      //Detections that were not reported yet
	details    []string //Of the first ones, without duplicates
}

// ScannerBanned reports a client that was banned by the scan protection. The first ban is
// sent at once, the following ones are summarized after the pause
func (m *Manager) ScannerBanned(source string, rule string, host string) {
	m.addDetection(TypeScanner, fmt.Sprintf("%s on %s (%s)", source, shorten(host), rule))
}

// ThreatDetected reports an attack in a request of the client, or sensitive data in the
// response to it. Summarized like the bans
func (m *Manager) ThreatDetected(clientIP string, rule string, host string, inResponse bool) {
	detail := fmt.Sprintf("%s from %s on %s", rule, clientIP, shorten(host))
	if inResponse {
		detail = fmt.Sprintf("%s in a response of %s to %s", rule, shorten(host), clientIP)
	}
	m.addDetection(TypeThreat, detail)
}

func (m *Manager) addDetection(alertType Type, detail string) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if !m.wants(alertType) {
		return
	}
	waiting := &m.bans
	if alertType == TypeThreat {
		waiting = &m.threats
	}
	waiting.count++
	if len(waiting.details) < maxListedDetections && !slices.Contains(waiting.details, detail) {
		waiting.details = append(waiting.details, detail)
	}
	m.reportDetections()
}

// reportDetections sends the waiting detections unless there was an alert recently, the mutex must be held
func (m *Manager) reportDetections() {
	m.reportSummary(TypeScanner, &m.bans, "Scanner banned", "%d scanners banned")
	m.reportSummary(TypeThreat, &m.threats, "Threat detected", "%d threats detected")
}

func (m *Manager) reportSummary(alertType Type, waiting *summary, title string, pluralTitle string) {
	if !m.wants(alertType) {
		*waiting = summary{}
		return
	}
	now := m.now()
	if waiting.count == 0 || (!waiting.lastReport.IsZero() && now.Sub(waiting.lastReport) < m.settings.cooldown()) {
		return
	}
	if waiting.count > 1 {
		title = fmt.Sprintf(pluralTitle, waiting.count)
	}
	message := strings.Join(waiting.details, "\n")
	if alertType == TypeThreat {
		message += "\nNothing was blocked, see Security Events"
	} else if more := waiting.count - len(waiting.details); more > 0 {
		message += fmt.Sprintf("\nand %d more, see Security Events", more)
	}
	*waiting = summary{lastReport: now}
	m.send(Alert{Type: alertType, Status: StatusInfo, Title: title, Message: message})
}

type failedLogin struct {
	time   time.Time
	source string
}

type loginState struct {
	failed     []failedLogin
	lastReport time.Time
	known      map[string]time.Time //Sources of successful logins and when they were last used
}

// LoginFailed counts a rejected login to the management interface. All addresses are counted
// together, as an attacker can use many. The username is not reported, people sometimes
// enter their password there
func (m *Manager) LoginFailed(ip string) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if !m.wants(TypeLogin) {
		m.logins.failed = nil
		return
	}
	now := m.now()
	window := time.Duration(m.settings.LoginWindowMinutes) * time.Minute
	failed := slices.DeleteFunc(m.logins.failed, func(login failedLogin) bool {
		return now.Sub(login.time) >= window
	})
	if len(failed) >= maxLoginTimes {
		failed = slices.Delete(failed, 0, 1)
	}
	m.logins.failed = append(failed, failedLogin{now, sourceOf(ip)})

	if len(m.logins.failed) < m.settings.LoginFailures ||
		(!m.logins.lastReport.IsZero() && now.Sub(m.logins.lastReport) < m.settings.cooldown()) {
		return
	}
	m.logins.lastReport = now
	sources := []string{}
	more := false
	for i := len(m.logins.failed) - 1; i >= 0; i-- {
		source := m.logins.failed[i].source
		if slices.Contains(sources, source) {
			continue
		}
		if len(sources) == maxLoginSources {
			more = true
			break
		}
		sources = append(sources, source)
	}
	from := strings.Join(sources, ", ")
	if more {
		from += " and others"
	}
	m.send(Alert{
		Type:    TypeLogin,
		Status:  StatusProblem,
		Title:   "Failed logins to the management interface",
		Message: fmt.Sprintf("%d failed logins within %d minutes, from %s.", len(m.logins.failed), m.settings.LoginWindowMinutes, from),
	})
}

// LoginSucceeded reports a login to the management interface if its address is new
func (m *Manager) LoginSucceeded(username string, ip string) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	source := sourceOf(ip)
	if !m.remember(source) || !m.wants(TypeLogin) {
		return
	}
	m.send(Alert{
		Type:    TypeLogin,
		Status:  StatusInfo,
		Title:   "Login from a new address",
		Message: fmt.Sprintf("%s logged in to the management interface from %s.", shorten(username), source),
	})
}

// TrustAddress remembers the address of an administrator who is already logged in
func (m *Manager) TrustAddress(ip string) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.remember(sourceOf(ip))
}

// remember returns true if the source of a login is new, the mutex must be held
func (m *Manager) remember(source string) bool {
	now := m.now()
	last, known := m.logins.known[source]
	if known && now.Sub(last) < 24*time.Hour {
		//Saves a write to the disk
		return false
	}
	m.logins.known[source] = now
	for len(m.logins.known) > maxKnownSources {
		oldest := source
		for other, used := range m.logins.known {
			if used.Before(m.logins.known[oldest]) {
				oldest = other
			}
		}
		delete(m.logins.known, oldest)
	}
	m.save("logins", m.logins.known)
	return !known
}

// sourceOf returns the /64 prefix of an IPv6 address, as clients change the rest of it regularly
func sourceOf(ip string) string {
	address, err := netip.ParseAddr(ip)
	if err != nil {
		return "an unknown address"
	}
	address = address.Unmap().WithZone("")
	if address.Is6() && !address.IsLoopback() {
		prefix, _ := address.Prefix(64)
		return prefix.String()
	}
	return address.String()
}

func shorten(text string) string {
	runes := []rune(text)
	if len(runes) > maxErrorLen {
		return string(runes[:maxErrorLen]) + "..."
	}
	return text
}
