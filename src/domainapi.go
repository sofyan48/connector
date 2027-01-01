package main

/*
	domainapi.go

	Startup, API handlers and backend of the domain API, see mod/domainapi
*/

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sofyan48/connector/mod/acme"
	"github.com/sofyan48/connector/mod/apitoken"
	"github.com/sofyan48/connector/mod/domainapi"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/dynamicproxy/redirection"
	"github.com/sofyan48/connector/mod/utils"
)

// domainAPITag marks the proxy hosts that the domain API may change
const domainAPITag = "domain-api"

// startDomainAPI must be called after the proxy router and the ACME handler are ready
func startDomainAPI() {
	domainAPI = domainapi.New(domainapi.Options{
		Database: sysdb,
		Logger:   SystemWideLogger,
		Backend:  domainBackend{},
	})
	domainAPI.Start()
}

type domainBackend struct{}

// host returns the proxy host of a domain if it belongs to the domain API
func (domainBackend) host(domain string) *dynamicproxy.ProxyEndpoint {
	value, _ := dynamicProxyRouter.ProxyEndpoints.Load(domain)
	endpoint, _ := value.(*dynamicproxy.ProxyEndpoint)
	if endpoint == nil || !slices.Contains(endpoint.Tags, domainAPITag) {
		return nil
	}
	return endpoint
}

func (b domainBackend) Upstream(domain string) (string, bool) {
	endpoint := b.host(domain)
	if endpoint == nil {
		return "", false
	}
	if len(endpoint.ActiveOrigins) == 0 {
		return "", true
	}
	origin := endpoint.ActiveOrigins[0]
	if origin.RequireTLS {
		return "https://" + origin.OriginIpOrDomain, true
	}
	return "http://" + origin.OriginIpOrDomain, true
}

// servedByOtherHost checks the names, wildcards and aliases of all other hosts. Otherwise
// a token could take over a subdomain that is served by a wildcard host.
func (domainBackend) servedByOtherHost(domain string) bool {
	found := false
	dynamicProxyRouter.ProxyEndpoints.Range(func(_, value any) bool {
		endpoint, ok := value.(*dynamicproxy.ProxyEndpoint)
		if !ok {
			return true
		}
		for _, name := range append([]string{endpoint.RootOrMatchingDomain}, endpoint.MatchingDomainAlias...) {
			if name == "*" {
				//Catches all unknown domains, this domain is not unknown anymore
				continue
			}
			if match, err := filepath.Match(strings.ToLower(name), domain); err == nil && match {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func (b domainBackend) SetHost(domain string, upstream string) error {
	scheme, address, _ := strings.Cut(upstream, "://")
	origin := &loadbalance.Upstream{
		SkipWebSocketOriginCheck: true, //Like hosts that are added in the panel
		Weight:                   1,
	}

	var endpoint *dynamicproxy.ProxyEndpoint
	if existing := b.host(domain); existing != nil {
		//Keep what the administrator changed, such as WAF rules
		endpoint = existing.Clone()
		if len(existing.ActiveOrigins) > 0 {
			origin = existing.ActiveOrigins[0].Clone()
		}
	} else {
		if b.servedByOtherHost(domain) {
			return domainapi.ErrConflict
		}
		created := dynamicproxy.GetDefaultProxyEndpoint()
		endpoint = &created
		endpoint.RootOrMatchingDomain = domain
		endpoint.Tags = []string{domainAPITag}
		//All domains share a few upstreams, checking them once per domain is useless
		endpoint.DisableUptimeMonitor = true
	}
	origin.OriginIpOrDomain = address
	origin.RequireTLS = scheme == "https"
	endpoint.ActiveOrigins = []*loadbalance.Upstream{origin}

	prepared, err := dynamicProxyRouter.PrepareProxyRoute(endpoint)
	if err != nil {
		return err
	}
	//Save it first, a host that is lost after a restart is worse than an error
	if err := SaveReverseProxyConfig(prepared); err != nil {
		return err
	}
	if err := dynamicProxyRouter.AddProxyRouteToRuntime(prepared); err != nil {
		return err
	}
	loadBalancer.ResetSessions()
	return nil
}

func (b domainBackend) RemoveHost(domain string) error {
	endpoint := b.host(domain)
	if endpoint == nil {
		return nil
	}
	if err := RemoveReverseProxyConfig(domain); err != nil {
		SystemWideLogger.PrintAndLog("domain-api", "Unable to remove the config file of "+domain, err)
	}
	if err := endpoint.Remove(); err != nil {
		return err
	}
	UpdateUptimeMonitorTargets()
	return nil
}

func (domainBackend) Certificate(domain string) (domainapi.Certificate, bool) {
	publicKey, _, err := tlsCertManager.GetCertificateByHostname(domain)
	if err != nil {
		return domainapi.Certificate{}, false
	}
	content, err := os.ReadFile(publicKey)
	if err != nil {
		return domainapi.Certificate{}, false
	}
	block, _ := pem.Decode(content)
	if block == nil {
		return domainapi.Certificate{}, false
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil || certificate.VerifyHostname(domain) != nil ||
		certificate.Issuer.String() == certificate.Subject.String() || //Self-signed
		time.Now().After(certificate.NotAfter) || time.Now().Before(certificate.NotBefore) {
		return domainapi.Certificate{}, false
	}
	return domainapi.Certificate{NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter}, true
}

func (domainBackend) CertificateFileExists(domain string) bool {
	file := filepath.Join(tlsCertManager.CertStore, domain)
	return utils.FileExists(file+".pem") || utils.FileExists(file+".key")
}

func (domainBackend) ObtainCertificate(domain string) error {
	ca, caURL, skipTLS := "Let's Encrypt", "", false
	sysdb.Read("acmepref", "prefca", &ca)
	if ca == "custom" {
		sysdb.Read("acmepref", "prefcaurl", &caURL)
		sysdb.Read("acmepref", "skipTLS", &skipTLS)
	}
	_, err := acmeHandler.ObtainCert([]string{domain}, domain, acmeAutoRenewer.RenewerConfig.Email, ca, caURL, skipTLS, acme.ChallengeOptions{}, 0, "")
	if err != nil {
		return err
	}
	return tlsCertManager.UpdateLoadedCertList()
}

func (domainBackend) RemoveCertificate(domain string) error {
	if err := tlsCertManager.RemoveCert(domain); err != nil {
		return err
	}
	//The renewal settings of the certificate
	err := os.Remove(filepath.Join(tlsCertManager.CertStore, domain+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// The slash keeps the rule of example.com from matching example.com.au
func redirectURLOf(domain string) string { return domain + "/" }

func (domainBackend) Redirects() []domainapi.Redirect {
	redirects := []domainapi.Redirect{}
	for _, rule := range redirectTable.GetAllRedirectRules() {
		if rule.Owner != domainAPITag {
			continue
		}
		redirects = append(redirects, domainapi.Redirect{
			Domain:     strings.TrimSuffix(rule.RedirectURL, "/"),
			Target:     rule.TargetURL,
			StatusCode: rule.StatusCode,
			KeepPath:   rule.ForwardChildpath,
			Enabled:    rule.Enabled,
		})
	}
	return redirects
}

// redirectedByOtherRule checks the rules that the administrator created, also the disabled
// ones and those for a part of the domain
func (domainBackend) redirectedByOtherRule(domain string) bool {
	address := redirectURLOf(domain)
	for _, rule := range redirectTable.GetAllRedirectRules() {
		if rule.Owner == domainAPITag {
			continue
		}
		if redirectTable.AllowRegex {
			if match, err := regexp.MatchString(rule.RedirectURL, address); err == nil && match {
				return true
			}
		}
		source := strings.ToLower(rule.RedirectURL)
		if strings.HasPrefix(source, address) || (source != "" && strings.HasPrefix(address, source)) {
			return true
		}
	}
	return false
}

func (b domainBackend) SetRedirect(redirect domainapi.Redirect) error {
	existing, exists := redirectTable.GetRule(redirectURLOf(redirect.Domain))
	if !exists || existing.Owner != domainAPITag {
		//A host of the domain API may stay, it provides the certificate
		if b.redirectedByOtherRule(redirect.Domain) || (b.host(redirect.Domain) == nil && b.servedByOtherHost(redirect.Domain)) {
			return domainapi.ErrConflict
		}
		existing = redirection.RedirectRule{DeviceType: "all"}
	}
	existing.Enabled = redirect.Enabled
	existing.RedirectURL = redirectURLOf(redirect.Domain)
	existing.TargetURL = redirect.Target
	existing.ForwardChildpath = redirect.KeepPath
	existing.StatusCode = redirect.StatusCode
	existing.Owner = domainAPITag
	return redirectTable.SetRule(existing)
}

func (domainBackend) RemoveRedirect(domain string) error {
	rule, exists := redirectTable.GetRule(redirectURLOf(domain))
	if !exists || rule.Owner != domainAPITag {
		return nil
	}
	return redirectTable.DeleteRedirectRule(rule.RedirectURL)
}

// Problem checks what the HTTP-01 challenge needs. Without the redirect, port 80
// answers the certificate authority with an error for all known hosts.
func (domainBackend) Problem() error {
	option := dynamicProxyRouter.Option
	switch {
	case !dynamicProxyRouter.Running:
		return errors.New("the proxy server is stopped")
	case acmeAutoRenewer.RenewerConfig.Email == "":
		return errors.New("no email address is set for ACME, see the auto renew settings of the certificates")
	case option.Port == 80:
		return errors.New("the proxy only listens on port 80, use port 443 with TLS")
	case option.Port != 443:
		return errors.New("the proxy must listen on port 443")
	case !option.UseTls:
		return errors.New("TLS is off, enable it in the Ingress settings")
	case !dynamicProxyRouter.GetPort80ListenerState() || !option.ForceHttpsRedirect:
		return errors.New("enable the HTTP server on port 80 and the redirect to HTTPS in the Ingress settings")
	}
	return nil
}

// HandleGetDomainAPI returns the settings, tokens and domains
func HandleGetDomainAPI(w http.ResponseWriter, r *http.Request) {
	problem := ""
	if err := (domainBackend{}).Problem(); err != nil {
		problem = err.Error()
	}
	js, _ := json.Marshal(struct {
		Settings domainapi.Settings
		Problem  string //Why certificates cannot be obtained
		Tokens   []apitoken.Info
		Domains  []domainapi.Domain
	}{domainAPI.Settings(), problem, domainAPI.Tokens(), domainAPI.List()})
	utils.SendJSONResponse(w, string(js))
}

// HandleSetDomainAPI changes the settings. Parameters: enabled, redirects, upstreams
// and targets with one entry per line
func HandleSetDomainAPI(w http.ResponseWriter, r *http.Request) {
	enabled, err := utils.PostBool(r, "enabled")
	if err != nil {
		utils.SendErrorResponse(w, "enabled not given or invalid")
		return
	}
	redirects, err := utils.PostBool(r, "redirects")
	if err != nil {
		redirects = domainAPI.Settings().Redirects
	}
	err = domainAPI.SetSettings(domainapi.Settings{
		Enabled:   enabled,
		Redirects: redirects,
		Upstreams: strings.Fields(r.PostFormValue("upstreams")),
		Targets:   strings.Fields(r.PostFormValue("targets")),
	})
	if err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleCreateDomainAPIToken returns the secret of a new token once. Parameters: name, days
func HandleCreateDomainAPIToken(w http.ResponseWriter, r *http.Request) {
	days, err := utils.PostInt(r, "days")
	if err != nil {
		utils.SendErrorResponse(w, "days not given or invalid")
		return
	}
	secret, err := domainAPI.CreateToken(r.PostFormValue("name"), days)
	if err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	js, _ := json.Marshal(struct{ Token string }{secret})
	utils.SendJSONResponse(w, string(js))
}

// HandleRevokeDomainAPIToken makes a token unusable. Parameter: id
func HandleRevokeDomainAPIToken(w http.ResponseWriter, r *http.Request) {
	if err := domainAPI.RevokeToken(r.PostFormValue("id")); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleRemoveDomainAPIDomain removes a domain with its host and certificate. Parameter: domain
func HandleRemoveDomainAPIDomain(w http.ResponseWriter, r *http.Request) {
	if err := domainAPI.Remove(r.PostFormValue("domain")); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}
