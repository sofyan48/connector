package zorxauth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestPasswordHashes(t *testing.T) {
	long := strings.Repeat("long password ", 20)
	for _, password := range []string{"secret", long} {
		hash, err := hashPassword(password)
		if err != nil {
			t.Fatal(err)
		}
		if isLegacyHash(hash) || !verifyPassword(hash, password) || verifyPassword(hash, password+"x") {
			t.Errorf("unexpected result for %q", password)
		}
	}
	if verifyPassword("", "") || verifyPassword("", "secret") {
		t.Error("user without password accepted")
	}
	legacy := legacyPasswordHash("secret")
	if !verifyPassword(legacy, "secret") || verifyPassword(legacy, legacy) {
		t.Error("unexpected result for a legacy hash")
	}
}

func TestUpgradePasswordHashes(t *testing.T) {
	ar, _ := newTestGateway(t)
	alice, _ := ar.getUserByUsername("alice")
	alice.PasswordHash = legacyPasswordHash("secret")
	ar.saveUser(alice, "alice")
	ar.saveUser(&User{Username: "nopassword"}, "")

	ar.upgradePasswordHashes()
	alice, _ = ar.getUserByUsername("alice")
	if isLegacyHash(alice.PasswordHash) || alice.ID != "alice-id" {
		t.Fatalf("unexpected user %+v", alice)
	}
	if !ar.ValidateUsername("alice", "secret") || ar.ValidateUsername("alice", "wrong") || ar.ValidateUsername("bob", "secret") {
		t.Error("unexpected validation result")
	}
	before := alice.PasswordHash
	ar.upgradePasswordHashes()
	alice, _ = ar.getUserByUsername("alice")
	if alice.PasswordHash != before {
		t.Error("hash upgraded twice")
	}
	if user, _ := ar.getUserByUsername("nopassword"); user.PasswordHash != "" {
		t.Error("user without password got a hash")
	}
}

func TestLoginClient(t *testing.T) {
	for _, test := range []struct{ remote, forwarded, want string }{
		{"127.0.0.1:1", "203.0.113.7", "203.0.113.7"},
		{"127.0.0.1:1", "1.1.1.1, 203.0.113.7", "203.0.113.7"}, //The first entry is forged
		{"[::1]:1", "2001:db8:1:2:3::4", "2001:db8:1:2::/64"},
		{"127.0.0.1:1", "", "127.0.0.1"},
		{"127.0.0.1:1", "forged", "127.0.0.1"},
		{"198.51.100.1:1", "203.0.113.7", "198.51.100.1"}, //Not from this machine
	} {
		r := httptest.NewRequest(http.MethodPost, "/login", nil)
		r.RemoteAddr = test.remote
		if test.forwarded != "" {
			r.Header.Set("X-Forwarded-For", test.forwarded)
		}
		if got := loginClient(r); got != test.want {
			t.Errorf("%+v: got %q", test, got)
		}
	}
}

func TestLoginFailureDelay(t *testing.T) {
	for failures, want := range map[int64]time.Duration{
		0: 0, 1: 100 * time.Millisecond, 3: 400 * time.Millisecond, 8: maxLoginFailureDelay, 1000: maxLoginFailureDelay,
	} {
		if got := loginFailureDelay(failures); got != want {
			t.Errorf("%d failures: got %s, want %s", failures, got, want)
		}
	}
}

func postLogin(gs *GatewayServer, path string, client string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Forwarded-For", client)
	r.RemoteAddr = "127.0.0.1:1"
	w := httptest.NewRecorder()
	gs.mux.ServeHTTP(w, r)
	return w
}

func failuresOf(ar *AuthRouter, client string) int64 {
	if counter, ok := ar.loginFailureCounter.Load(client); ok {
		return *counter.(*int64)
	}
	return 0
}

func TestLoginLimits(t *testing.T) {
	ar, gs := newTestGateway(t)
	ar.Options.RateLimitPerIp = 5
	ar.Options.UseExpotentialBackoff = false
	alice, _ := ar.getUserByUsername("alice")
	alice.PasswordHash = legacyPasswordHash("secret")
	alice.Enable2FA = true
	alice.TOTPSecret = "JBSWY3DPEHPK3PXP"
	ar.saveUser(alice, "alice")

	const attacker, owner = "203.0.113.7", "203.0.113.8"
	wrong := url.Values{"username": {"alice"}, "password": {"wrong"}, "redirect": {"/"}}
	for i := 0; i < 5; i++ {
		if w := postLogin(gs, "/login", attacker, wrong); w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: got %d", i, w.Code)
		}
	}
	if w := postLogin(gs, "/login", attacker, wrong); w.Code != http.StatusTooManyRequests {
		t.Errorf("above the limit: got %d", w.Code)
	}

	//Others can still log in, and a correct password does not reset failed 2FA codes
	right := url.Values{"username": {"alice"}, "password": {"secret"}, "redirect": {"/"}}
	verify := func(code string) int {
		w := postLogin(gs, "/login", owner, right)
		_, rest, ok := strings.Cut(w.Body.String(), `"totp_token":"`)
		if !ok {
			t.Fatalf("no 2FA step: %d %s", w.Code, w.Body)
		}
		token, _, _ := strings.Cut(rest, `"`)
		return postLogin(gs, "/totp-verify", owner, url.Values{"totp_token": {token}, "totp_code": {code}}).Code
	}
	first, second := verify("x"), verify("x")
	if first != http.StatusUnauthorized || second != http.StatusUnauthorized || failuresOf(ar, owner) != 2 {
		t.Errorf("failed 2FA codes not counted: %d", failuresOf(ar, owner))
	}
	code, _ := totp.GenerateCode(alice.TOTPSecret, time.Now())
	if verify(code) != http.StatusOK || failuresOf(ar, owner) != 0 {
		t.Error("login with 2FA failed")
	}

	ar.resetLoginCounters()
	if failuresOf(ar, attacker) != 2 {
		t.Errorf("failures not halved: %d", failuresOf(ar, attacker))
	}
	if w := postLogin(gs, "/login", attacker, wrong); w.Code != http.StatusUnauthorized {
		t.Errorf("after a minute: got %d", w.Code)
	}
}
