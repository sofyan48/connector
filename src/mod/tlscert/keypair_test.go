package tlscert

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/info/logger"
)

// newKeyPair returns a PEM encoded certificate, issued by a CA with the given name
func newKeyPair(t testing.TB, issuer string, names []string, ips ...net.IP) (certPEM []byte, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	template := &x509.Certificate{SerialNumber: serial, DNSNames: names, IPAddresses: ips, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	parent := &x509.Certificate{Subject: pkix.Name{CommonName: issuer}}
	certDER, err := x509.CreateCertificate(rand.Reader, template, parent, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

func writeFile(t testing.TB, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
}

func newTestManager(t testing.TB) *Manager {
	t.Helper()
	t.Chdir(t.TempDir()) //The fallback certificate is written to ./tmp
	if err := os.Mkdir("tmp", 0775); err != nil {
		t.Fatal(err)
	}
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewManager("certs", log)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func servedCert(t testing.TB, m *Manager, serverName string) *tls.Certificate {
	t.Helper()
	cert, err := m.GetCert(&tls.ClientHelloInfo{ServerName: serverName})
	if err != nil || cert == nil {
		t.Fatalf("no certificate for %s: %v", serverName, err)
	}
	return cert
}

func expectCert(t testing.TB, m *Manager, serverName string, certPEM []byte) {
	t.Helper()
	block, _ := pem.Decode(certPEM)
	if !bytes.Equal(servedCert(t, m, serverName).Certificate[0], block.Bytes) {
		t.Errorf("wrong certificate served for %s", serverName)
	}
}

func TestGetCertFollowsFiles(t *testing.T) {
	m := newTestManager(t)
	public, secret := filepath.Join(m.CertStore, "example.com.pem"), filepath.Join(m.CertStore, "example.com.key")
	oldCert, oldKey := newKeyPair(t, "CA", []string{"example.com"})
	writeFile(t, public, oldCert)
	writeFile(t, secret, oldKey)
	expectCert(t, m, "example.com", oldCert)
	first, second := servedCert(t, m, "example.com"), servedCert(t, m, "example.com")
	if first != second {
		t.Error("the unchanged certificate was loaded again")
	}

	//The auto renewer writes both files one after the other, without UpdateLoadedCertList
	newCert, newKey := newKeyPair(t, "CA", []string{"example.com"})
	writeFile(t, public, newCert)
	expectCert(t, m, "example.com", oldCert) //The old certificate until the key is there too
	writeFile(t, secret, newKey)
	expectCert(t, m, "example.com", newCert)

	//A removed certificate is neither served nor kept in memory
	if err := m.RemoveCert("example.com"); err != nil {
		t.Fatal(err)
	}
	if _, found := m.keyPairs.Load(public); found {
		t.Error("the private key of a removed certificate is still in memory")
	}
	builtIn, err := os.ReadFile("tmp/localhost.pem")
	if err != nil {
		t.Fatal(err)
	}
	expectCert(t, m, "example.com", builtIn)
}

func TestCertIndexFindsLikeFullScan(t *testing.T) {
	var certs []*CertCache
	add := func(issuer string, names []string, ips ...net.IP) {
		certPEM, _ := newKeyPair(t, issuer, names, ips...)
		block, _ := pem.Decode(certPEM)
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		certs = append(certs, &CertCache{Cert: cert, PubKey: fmt.Sprint(len(certs))})
	}
	add("CA", []string{"example.com", "www.example.com"})
	add("CA", []string{"*.example.com", "Upper.Example.org"})
	add("CA", []string{"shop.example.com", "*.a.example.com"})
	add("internal.example.net", []string{"other.example.net"})
	add("CA", []string{"internal.example.net"})
	add("CA", nil, net.ParseIP("192.0.2.1"), net.ParseIP("2001:db8::1"))
	add("", []string{"*.*.example.org", "_srv.example.org"})
	index := newCertIndex(certs)

	for _, name := range []string{
		"", ".", "example.com", "EXAMPLE.com", "example.com.", "www.example.com", "shop.example.com", "Shop.example.com.",
		"x.example.com", "x.y.example.com", "x.a.example.com", "a.example.com", ".example.com", "upper.example.org",
		"internal.example.net", "Internal.example.net", "other.example.net", "CA", "ca", "192.0.2.1", "192.0.2.2",
		"2001:db8::1", "[2001:db8::1]", "x.y.example.org", "*.*.example.org", "*.example.com", "_srv.example.org", "unknown.test",
	} {
		var want *CertCache
		for _, entry := range certs {
			if entry.Cert.VerifyHostname(name) == nil || entry.Cert.Issuer.CommonName == name {
				want = entry
				break
			}
		}
		if got := index.find(name); got != want {
			t.Errorf("%q: got %+v, want %+v", name, got, want)
		}
	}
}

// Handshakes must always get a certificate while it is renewed
func TestGetCertDuringRenewal(t *testing.T) {
	m := newTestManager(t)
	public, secret := filepath.Join(m.CertStore, "example.com.pem"), filepath.Join(m.CertStore, "example.com.key")
	write := func() []byte {
		cert, key := newKeyPair(t, "CA", []string{"example.com"})
		writeFile(t, public, cert)
		writeFile(t, secret, key)
		return cert
	}
	write()
	servedCert(t, m, "example.com")

	stop := make(chan struct{})
	var handshakes sync.WaitGroup
	for range 4 {
		handshakes.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					if cert, err := m.GetCert(&tls.ClientHelloInfo{ServerName: "example.com"}); cert == nil || err != nil {
						t.Errorf("no certificate during the renewal: %v", err)
						return
					}
				}
			}
		})
	}
	var last []byte
	for range 50 {
		last = write()
		m.UpdateLoadedCertList()
	}
	close(stop)
	handshakes.Wait()
	expectCert(t, m, "example.com", last)
}

func BenchmarkGetCert(b *testing.B) {
	m := newTestManager(b)
	for i := range 2000 {
		name := fmt.Sprintf("shop%d.com", i)
		cert, key := newKeyPair(b, "CA", []string{name, "www." + name})
		writeFile(b, filepath.Join(m.CertStore, name+".pem"), cert)
		writeFile(b, filepath.Join(m.CertStore, name+".key"), key)
	}
	m.UpdateLoadedCertList()
	for _, name := range []string{"shop1000.com", "www.shop1000.com", "unknown.com"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				servedCert(b, m, name)
			}
		})
	}
}
