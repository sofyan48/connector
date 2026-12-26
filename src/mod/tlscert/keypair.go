package tlscert

import (
	"crypto/tls"
	"net"
	"os"
	"strings"
	"time"
)

/*
	keypair.go

	Keeps the parsed certificates in memory and finds them by hostname, so that a TLS
	handshake neither reads and parses the files nor checks all certificates.
*/

// fileVersion changes when a file is written again
type fileVersion struct {
	modified time.Time
	size     int64
}

func versionOf(path string) (fileVersion, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileVersion{}, err
	}
	return fileVersion{info.ModTime(), info.Size()}, nil
}

type cachedKeyPair struct {
	certificate    *tls.Certificate
	public, secret fileVersion
}

// loadKeyPair returns the certificate from memory, or from disk if a file changed. Files are
// checked each time as they are also changed without a call to UpdateLoadedCertList, by the
// auto renewer and by external programs. If the changed files cannot be loaded it returns
// the error together with the previous certificate, which is nil if there is none.
func (m *Manager) loadKeyPair(pubKey string, priKey string) (*tls.Certificate, error) {
	var previous *tls.Certificate
	value, _ := m.keyPairs.Load(pubKey)
	cached, _ := value.(*cachedKeyPair)
	if cached != nil {
		previous = cached.certificate
	}

	//Before reading them, a change in between is then noticed the next time
	public, err := versionOf(pubKey)
	if err != nil {
		return previous, err
	}
	secret, err := versionOf(priKey)
	if err != nil {
		return previous, err
	}
	if cached != nil && cached.public == public && cached.secret == secret {
		return cached.certificate, nil
	}

	certificate, err := tls.LoadX509KeyPair(pubKey, priKey)
	if err != nil {
		return previous, err
	}
	m.keyPairs.Store(pubKey, &cachedKeyPair{&certificate, public, secret})
	return &certificate, nil
}

// forgetKeyPairsExcept drops the private keys of removed certificates from memory
func (m *Manager) forgetKeyPairsExcept(pubKeys map[string]bool) {
	m.keyPairs.Range(func(key, _ any) bool {
		if !pubKeys[key.(string)] {
			m.keyPairs.Delete(key)
		}
		return true
	})
}

// certIndex finds the first certificate of a list that is valid for a hostname
type certIndex struct {
	certs   []*CertCache
	names   map[string][]int //Lowercase DNS name, may start with "*." -> positions in certs
	issuers map[string][]int //Common name of the issuer -> positions in certs
	withIPs []int            //Certificates with IP addresses
}

func newCertIndex(certs []*CertCache) *certIndex {
	index := &certIndex{certs: certs, names: map[string][]int{}, issuers: map[string][]int{}}
	for i, entry := range certs {
		for _, name := range entry.Cert.DNSNames {
			name = strings.ToLower(name)
			index.names[name] = append(index.names[name], i)
		}
		issuer := entry.Cert.Issuer.CommonName
		index.issuers[issuer] = append(index.issuers[issuer], i)
		if len(entry.Cert.IPAddresses) > 0 {
			index.withIPs = append(index.withIPs, i)
		}
	}
	return index
}

// find returns the first certificate that is valid for the server name or issued by it
func (index *certIndex) find(serverName string) *CertCache {
	if index == nil {
		return nil
	}
	first := len(index.certs)
	//The index only narrows down the candidates, the certificate decides
	check := func(positions []int) {
		for _, i := range positions {
			if i >= first {
				return
			}
			if cert := index.certs[i].Cert; cert.VerifyHostname(serverName) == nil || cert.Issuer.CommonName == serverName {
				first = i
				return
			}
		}
	}

	check(index.issuers[serverName])
	name := strings.ToLower(serverName)
	check(index.names[name])
	name = strings.TrimSuffix(name, ".")
	check(index.names[name])
	if _, parent, found := strings.Cut(name, "."); found {
		check(index.names["*."+parent])
	}
	if net.ParseIP(strings.Trim(serverName, "[]")) != nil {
		check(index.withIPs)
	}
	if first == len(index.certs) {
		return nil
	}
	return index.certs[first]
}
