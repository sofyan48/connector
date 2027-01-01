package domainapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/database/dbinc"
	"github.com/sofyan48/connector/mod/info/logger"
)

type fakeBackend struct {
	mutex       sync.Mutex //For the maps
	hosts       map[string]string
	redirects   map[string]Redirect
	conflicts   map[string]bool
	certs       map[string]Certificate
	files       map[string]bool
	obtainErr   error
	duringOrder func()
	orders      int
	problem     error
	now         *time.Time
}

func (b *fakeBackend) Upstream(domain string) (string, bool) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	upstream, ok := b.hosts[domain]
	return upstream, ok
}

func (b *fakeBackend) SetHost(domain string, upstream string) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.conflicts[domain] {
		return ErrConflict
	}
	b.hosts[domain] = upstream
	return nil
}

func (b *fakeBackend) RemoveHost(domain string) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	delete(b.hosts, domain)
	return nil
}

func (b *fakeBackend) Certificate(domain string) (Certificate, bool) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	certificate, ok := b.certs[domain]
	return certificate, ok && b.now.Before(certificate.NotAfter)
}

func (b *fakeBackend) CertificateFileExists(domain string) bool {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.files[domain]
}

func (b *fakeBackend) ObtainCertificate(domain string) error {
	b.orders++
	if b.duringOrder != nil {
		b.duringOrder()
	}
	if b.obtainErr != nil {
		return b.obtainErr
	}
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.files[domain] = true
	b.certs[domain] = Certificate{*b.now, b.now.Add(90 * 24 * time.Hour)}
	return nil
}

func (b *fakeBackend) RemoveCertificate(domain string) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	delete(b.certs, domain)
	delete(b.files, domain)
	return nil
}

func (b *fakeBackend) Redirects() []Redirect {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	list := []Redirect{}
	for _, redirect := range b.redirects {
		list = append(list, redirect)
	}
	return list
}

func (b *fakeBackend) SetRedirect(redirect Redirect) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.conflicts[redirect.Domain] {
		return ErrConflict
	}
	b.redirects[redirect.Domain] = redirect
	return nil
}

func (b *fakeBackend) RemoveRedirect(domain string) error {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	delete(b.redirects, domain)
	return nil
}

func (b *fakeBackend) Problem() error { return b.problem }

const setUpstream = `{"upstream":"http://10.0.0.5:3000"}`

type apiTest struct {
	*testing.T
	m       *Manager
	backend *fakeBackend
	dns     map[string]string
	now     time.Time
	token   string
	reopen  func()
}

func newAPITest(t *testing.T) *apiTest {
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"), dbinc.BackendBoltDB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	test := &apiTest{T: t, now: time.Now(), dns: map[string]string{}}
	test.backend = &fakeBackend{hosts: map[string]string{}, redirects: map[string]Redirect{}, conflicts: map[string]bool{}, certs: map[string]Certificate{}, files: map[string]bool{}, now: &test.now}
	test.reopen = func() {
		test.m = New(Options{Database: db, Logger: log, Backend: test.backend})
		test.m.now = func() time.Time { return test.now }
		test.m.lookup = func(_ context.Context, host string) ([]netip.Addr, error) {
			addresses := []netip.Addr{}
			for _, address := range strings.Fields(test.dns[host]) {
				addresses = append(addresses, netip.MustParseAddr(address))
			}
			if len(addresses) == 0 {
				return nil, errors.New("no such host")
			}
			return addresses, nil
		}
	}
	test.reopen()
	if err := test.m.SetSettings(Settings{Enabled: true, Redirects: true}); err != nil {
		t.Fatal(err)
	}
	if test.token, err = test.m.CreateToken("app", 0); err != nil {
		t.Fatal(err)
	}
	return test
}

// call returns the status code and the domain or the error code
func (t *apiTest) call(method string, path string, body string) (int, Domain, string) {
	t.Helper()
	r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+t.token)
	w := httptest.NewRecorder()
	t.m.Handler().ServeHTTP(w, r)
	answer := struct {
		Domain
		Error json.RawMessage `json:"error"`
	}{}
	if w.Code != http.StatusNoContent {
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
	}
	failure := struct{ Code string }{}
	if json.Unmarshal(answer.Error, &failure) != nil {
		json.Unmarshal(answer.Error, &answer.Domain.Error)
	}
	return w.Code, answer.Domain, failure.Code
}

// run does all checks that are due, then orders the certificates
func (t *apiTest) run() {
	for {
		started, _ := t.m.startChecks()
		if started == 0 {
			break
		}
		t.m.checks.Wait()
	}
	t.m.issueQueued()
}

// expect advances the time, runs the worker and checks the status of customer.com
func (t *apiTest) expect(after time.Duration, status string, reason string) Domain {
	t.Helper()
	t.now = t.now.Add(after)
	t.run()
	_, domain, _ := t.call("GET", "domains/customer.com", "")
	if domain.Status != status || !strings.Contains(domain.Error, reason) || (reason == "") != (domain.Error == "") {
		t.Fatalf("got %s %q, want %s %q", domain.Status, domain.Error, status, reason)
	}
	return domain
}

func TestLifecycle(tt *testing.T) {
	t := newAPITest(tt)
	code, domain, _ := t.call("PUT", "domains/Customer.com.", setUpstream)
	if code != 201 || domain.Domain != "customer.com" || domain.Upstream != "http://10.0.0.5:3000" {
		t.Fatalf("created: %d %+v", code, domain)
	}
	t.expect(0, StatusWaitingDNS, "no DNS records")
	if t.backend.orders != 0 {
		t.Fatal("certificate requested without DNS records")
	}
	t.dns["customer.com"] = "192.0.2.1"
	if domain := t.expect(dnsFastInterval, StatusActive, ""); domain.CertificateExpires == nil {
		t.Error("no expiry")
	}

	//Kept after a restart, renewed after two thirds of the lifetime
	t.reopen()
	t.expect(59*24*time.Hour, StatusActive, "")
	if t.backend.orders != 1 {
		t.Errorf("renewed too early")
	}
	t.expect(25*time.Hour, StatusActive, "")
	if t.backend.orders != 2 {
		t.Errorf("not renewed")
	}

	//Stays active without DNS records, until the certificate expires
	delete(t.dns, "customer.com")
	t.expect(61*24*time.Hour, StatusActive, "no DNS records")
	t.expect(31*24*time.Hour, StatusWaitingDNS, "no DNS records")
	t.expect(dnsMaxWait+time.Hour, StatusFailed, "no DNS records")
	t.dns["customer.com"] = "192.0.2.1"
	t.expect(24*time.Hour, StatusFailed, "no DNS records") //Until the client asks again
	if code, _, _ := t.call("PUT", "domains/customer.com", ""); code != 200 {
		t.Errorf("PUT again: %d", code)
	}
	t.expect(0, StatusActive, "")

	if code, _, _ := t.call("DELETE", "domains/customer.com", ""); code != 204 || len(t.backend.hosts)+len(t.backend.certs) != 0 {
		t.Errorf("removed: %d, left %v %v", code, t.backend.hosts, t.backend.certs)
	}
	t.reopen()
	if code, _, _ := t.call("GET", "domains/customer.com", ""); code != 404 {
		t.Errorf("after removing: %d", code)
	}
}

func TestOrderFailures(tt *testing.T) {
	t := newAPITest(tt)
	t.dns["customer.com"] = "2001:db8::1"
	t.backend.obtainErr = errors.New("rejected")
	t.call("PUT", "domains/customer.com", setUpstream)
	t.expect(0, StatusIssuing, "rejected")
	for range 5 { //Asking again must not cause more orders
		t.call("PUT", "domains/customer.com", setUpstream)
		t.expect(time.Minute, StatusIssuing, "rejected")
	}
	if t.backend.orders != 1 {
		t.Errorf("%d orders", t.backend.orders)
	}
	for i := 2; i < maxFailures; i++ {
		t.expect(maxOrderPause, StatusIssuing, "rejected")
	}
	t.expect(maxOrderPause, StatusFailed, "rejected")
	t.expect(100*24*time.Hour, StatusFailed, "rejected")
	if t.backend.orders != maxFailures {
		t.Errorf("%d orders", t.backend.orders)
	}
	t.backend.obtainErr = nil
	t.call("PUT", "domains/customer.com", setUpstream)
	t.expect(0, StatusActive, "")

	t.backend.problem = errors.New("port 80 is off")
	t.now = t.now.Add(70 * 24 * time.Hour)
	t.expect(0, StatusActive, "port 80 is off")
}

// The client corrected the cause and asks again, this does not wait for the whole pause
func TestRetryAfterFailures(tt *testing.T) {
	t := newAPITest(tt)
	t.dns["customer.com"] = "198.51.100.9"
	t.backend.obtainErr = errors.New("rejected")
	t.call("PUT", "domains/customer.com", setUpstream)
	t.expect(0, StatusIssuing, "rejected")
	t.expect(minOrderPause, StatusIssuing, "rejected") //The next pause is twice as long
	t.backend.obtainErr = nil
	t.expect(minOrderPause, StatusIssuing, "rejected")
	if t.backend.orders != 2 {
		t.Errorf("%d orders", t.backend.orders)
	}
	t.call("PUT", "domains/customer.com", "")
	t.expect(0, StatusActive, "")
}

func TestProblemFixed(tt *testing.T) {
	t := newAPITest(tt)
	t.dns["customer.com"] = "192.0.2.1"
	t.backend.problem = errors.New("port 80 is off")
	t.call("PUT", "domains/customer.com", setUpstream)
	t.expect(0, StatusIssuing, "port 80 is off")
	t.backend.problem = nil
	t.call("PUT", "domains/customer.com", setUpstream) //Does not wait for the next regular check
	t.expect(minCheckPause, StatusActive, "")
}

func TestOtherCertificates(tt *testing.T) {
	t := newAPITest(tt)
	//A wildcard certificate of the administrator is used as it is
	t.backend.certs["customer.com"] = Certificate{t.now, t.now.Add(24 * time.Hour)}
	t.call("PUT", "domains/customer.com", setUpstream)
	t.expect(0, StatusActive, "")
	t.expect(23*time.Hour, StatusActive, "")
	if t.backend.orders != 0 {
		t.Error("replaced a certificate that is not its own")
	}
	//Never overwrite uploaded files, also when they expired
	t.dns["customer.com"] = "192.0.2.1"
	t.backend.files["customer.com"] = true
	t.expect(2*time.Hour, StatusIssuing, "not valid")
	t.call("DELETE", "domains/customer.com", "")
	if t.backend.orders != 0 || !t.backend.files["customer.com"] {
		t.Error("an uploaded certificate was replaced or removed")
	}
}

func TestRemovedDuringOrder(tt *testing.T) {
	t := newAPITest(tt)
	t.dns["customer.com"] = "192.0.2.1"
	t.call("PUT", "domains/customer.com", setUpstream)
	t.backend.duringOrder = func() { t.call("DELETE", "domains/customer.com", "") }
	t.run()
	if len(t.backend.files) != 0 || len(t.m.List()) != 0 {
		t.Error("the certificate of a removed domain was kept")
	}

	t.now = t.now.Add(time.Hour)
	t.call("PUT", "domains/customer.com", setUpstream)
	t.backend.duringOrder = func() {
		t.call("DELETE", "domains/customer.com", "")
		t.call("PUT", "domains/customer.com", setUpstream)
	}
	t.run()
	t.expect(0, StatusActive, "")
	t.call("DELETE", "domains/customer.com", "")
	if len(t.backend.files) != 0 {
		t.Error("the certificate does not belong to the domain that was added again")
	}
}

func TestOrderLimit(tt *testing.T) {
	t := newAPITest(tt)
	for i := range orderBurst + 5 {
		domain := string(rune('a'+i)) + ".customer.com"
		t.dns[domain] = "192.0.2.1"
		if code, _, _ := t.call("PUT", "domains/"+domain, setUpstream); code != 201 {
			t.Fatalf("%s: %d", domain, code)
		}
	}
	t.run()
	if t.backend.orders != orderBurst {
		t.Errorf("%d orders at once", t.backend.orders)
	}
	for range 5 {
		t.now = t.now.Add(orderInterval)
		t.run()
	}
	if t.backend.orders != orderBurst+5 {
		t.Errorf("%d orders in the end", t.backend.orders)
	}
}

// While a domain waits for its turn its records may change, this must not cost an order
func TestQueuedDomainChanges(tt *testing.T) {
	t := newAPITest(tt)
	t.m.orders.AllowN(t.now, orderBurst)
	t.dns["customer.com"] = "192.0.2.1"
	t.call("PUT", "domains/customer.com", setUpstream)
	if domain := t.expect(0, StatusIssuing, ""); domain.NextCheck != nil {
		t.Error("a queued domain has no known time")
	}
	t.call("PUT", "domains/customer.com", setUpstream) //Keeps its place
	if started, _ := t.m.startChecks(); started != 0 {
		t.Error("a queued domain was checked again")
	}
	t.reopen() //The queue is not stored
	t.m.orders.AllowN(t.now, orderBurst)
	t.expect(0, StatusIssuing, "")

	delete(t.dns, "customer.com")
	t.expect(orderInterval, StatusWaitingDNS, "no DNS records")
	if t.backend.orders != 0 {
		t.Error("ordered without DNS records")
	}
	t.dns["customer.com"] = "192.0.2.1"
	t.expect(dnsFastInterval, StatusActive, "")
}

// Domains whose DNS servers do not answer must not hold up the others
func TestSlowDNS(tt *testing.T) {
	t := newAPITest(tt)
	lookup := t.m.lookup
	release := make(chan struct{})
	var running, most atomic.Int32
	t.m.lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if !strings.HasSuffix(host, ".slow.com") {
			return lookup(ctx, host)
		}
		most.Store(max(most.Load(), running.Add(1)))
		defer running.Add(-1)
		<-release
		return nil, errors.New("timeout")
	}
	add := func(domain string, lastCheck time.Time) {
		t.backend.SetHost(domain, "http://10.0.0.5:3000")
		t.m.mutex.Lock()
		defer t.m.mutex.Unlock()
		t.m.domains[domain] = &record{Created: t.now, Status: StatusWaitingDNS, Error: "the domain has no DNS records yet", Since: t.now, NextCheck: t.now, LastCheck: lastCheck}
	}
	for i := range maxDomains - 1 {
		add(fmt.Sprintf("d%d.slow.com", i), t.now.Add(-time.Hour))
	}
	if started, _ := t.m.startChecks(); started != maxChecks {
		t.Fatalf("%d checks started", started)
	}
	if started, _ := t.m.startChecks(); started != 0 {
		t.Fatalf("%d checks above the limit", started)
	}

	//One free slot is enough for a new domain, although thousands are due for longer
	add("customer.com", time.Time{})
	t.dns["customer.com"] = "192.0.2.1"
	release <- struct{}{}
	<-t.m.wake
	if started, _ := t.m.startChecks(); started != 1 {
		t.Fatalf("%d checks started in the free slot", started)
	}
	<-t.m.wake
	t.m.issueQueued()
	if domain, _ := t.m.Get("customer.com"); domain.Status != StatusActive {
		t.Error("the new domain had to wait")
	}

	close(release)
	start := time.Now()
	t.run()
	t.Logf("%d checks in %s", maxDomains, time.Since(start))
	t.m.mutex.Lock()
	defer t.m.mutex.Unlock()
	for domain, d := range t.m.domains {
		if !d.NextCheck.After(t.now) {
			t.Fatalf("%s was not checked", domain)
		}
	}
	if most.Load() > maxChecks {
		t.Errorf("%d checks at the same time", most.Load())
	}
}

// Runs the real loops, mostly for the race detector
func TestStart(tt *testing.T) {
	t := newAPITest(tt)
	t.dns["a.customer.com"], t.dns["b.customer.com"] = "192.0.2.1", "192.0.2.1"
	for _, domain := range []string{"a.customer.com", "b.customer.com", "c.customer.com"} {
		t.call("PUT", "domains/"+domain, setUpstream)
	}
	t.m.Start()
	defer t.m.Close()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		list := t.m.List()
		if list[0].Status == StatusActive && list[1].Status == StatusActive && list[2].Error != "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("not done: %+v", list)
		}
	}
}

func TestRequests(tt *testing.T) {
	t := newAPITest(tt)
	t.backend.conflicts["admin.example.com"] = true
	for _, test := range []struct {
		method, path, body string
		code               int
		reason             string
	}{
		{"PUT", "domains/admin.example.com", setUpstream, 409, "conflict"},
		{"PUT", "domains/*.customer.com", "", 400, "invalid_request"},
		{"PUT", "domains/localhost", "", 400, "invalid_request"},
		{"PUT", "domains/192.0.2.1", "", 400, "invalid_request"},
		{"PUT", "domains/a..com", "", 400, "invalid_request"},
		{"PUT", "domains/..%2F..%2Froot.com", "", 400, "invalid_request"},
		{"PUT", "domains/a_b.com", "", 400, "invalid_request"},
		{"PUT", "domains/a.com", "", 400, "invalid_request"}, //A new domain needs an upstream
		{"PUT", "domains/a.com", `{"upstream":"http://10.0.0.5:3000/path"}`, 400, "invalid_request"},
		{"PUT", "domains/a.com", `{"other":1}`, 400, "invalid_request"},
		{"PUT", "domains/a.com", `{`, 400, "invalid_request"},
		{"DELETE", "domains/a.com", "", 404, "not_found"},
		{"POST", "domains/a.com", "", 405, "method_not_allowed"},
		{"GET", "tokens", "", 404, "not_found"},
		{"PUT", "domains/a.com", `{"upstream":"https://10.0.0.6"}`, 201, ""},
		{"PUT", "domains/a.com", "", 200, ""}, //Keeps its upstream
		{"PUT", "domains/m%C3%BCnchen.de", setUpstream, 201, ""},
	} {
		if code, _, reason := t.call(test.method, test.path, test.body); code != test.code || reason != test.reason {
			t.Errorf("%s %s %s: got %d %s", test.method, test.path, test.body, code, reason)
		}
	}
	if len(t.backend.hosts) != 2 || t.backend.hosts["a.com"] != "https://10.0.0.6" || t.backend.hosts["xn--mnchen-3ya.de"] == "" {
		t.Errorf("unexpected hosts %v", t.backend.hosts)
	}

	//Removed in the management interface
	delete(t.backend.hosts, "a.com")
	if _, domain, _ := t.call("GET", "domains/a.com", ""); domain.Status != StatusFailed {
		t.Errorf("host missing: %+v", domain)
	}
	if t.call("PUT", "domains/a.com", setUpstream); t.backend.hosts["a.com"] == "" {
		t.Error("the host was not created again")
	}

	secret := t.token
	for _, token := range []string{"", "wrong"} {
		t.token = token
		if code, _, _ := t.call("GET", "domains", ""); code != 401 {
			t.Errorf("token %q: %d", token, code)
		}
	}
	t.token = secret
	settings := t.m.Settings()
	settings.Enabled = false
	t.m.SetSettings(settings)
	if code, _, reason := t.call("GET", "domains", ""); code != 404 || reason != "disabled" {
		t.Errorf("disabled: %d %s", code, reason)
	}
	settings.Enabled = true
	t.m.SetSettings(settings)
	t.m.RevokeToken(t.m.Tokens()[0].ID)
	if code, _, _ := t.call("GET", "domains", ""); code != 401 {
		t.Errorf("revoked: %d", code)
	}
}
