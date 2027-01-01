package acme

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChallengeOptions(t *testing.T) {
	httpCert := &CertificateInfoJSON{}
	dnsCert := &CertificateInfoJSON{UseDNS: true, DisableRecursiveNssCheck: true}
	authoritative := &CertificateInfoJSON{UseDNS: true, DisableAuthoritativeNssCheck: true}

	for name, c := range map[string]struct {
		form   string
		stored *CertificateInfoJSON
		want   [3]bool //DNS, disable recursive, disable authoritative
	}{
		"new, nothing set":              {"", nil, [3]bool{}},
		"new with DNS":                  {"dns=true&disable_recursive_nss_check=true", nil, [3]bool{true, true, false}},
		"HTTP to DNS":                   {"dns=true&disable_recursive_nss_check=true", httpCert, [3]bool{true, true, false}},
		"DNS to HTTP":                   {"dns=false", dnsCert, [3]bool{false, true, false}},
		"nothing set keeps DNS":         {"", dnsCert, [3]bool{true, true, false}},
		"invalid value keeps DNS":       {"dns=maybe", dnsCert, [3]bool{true, true, false}},
		"recursive check back on":       {"dns=true&disable_recursive_nss_check=false", dnsCert, [3]bool{true, false, false}},
		"authoritative check back on":   {"disable_authoritative_nss_check=false", authoritative, [3]bool{true, false, false}},
		"authoritative check stays off": {"dns=true", authoritative, [3]bool{true, false, true}},
	} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(c.form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		dns, recursive, authoritative := challengeOptionsOf(r).resolve(c.stored)
		if got := [3]bool{dns, recursive, authoritative}; got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
