package main

/*
	alert.go

	Startup and API handlers of the alerts, see mod/alert
*/

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/sofyan48/connector/mod/alert"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
	"github.com/sofyan48/connector/mod/netutils"
	"github.com/sofyan48/connector/mod/uptime"
	"github.com/sofyan48/connector/mod/utils"
)

// startAlerts must be called before the modules that report something
func startAlerts() {
	nodeName, _ := os.Hostname()
	alertManager = alert.New(alert.Options{
		Database:     sysdb,
		Logger:       SystemWideLogger,
		NodeName:     nodeName,
		Certificates: listStoredCertificates,
	})
	alertManager.Start()
}

// listStoredCertificates reads the validity of all certificates in the certificate store
func listStoredCertificates() []alert.Certificate {
	certificates := []alert.Certificate{}
	files, err := os.ReadDir(CONF_CERT_STORE)
	if err != nil {
		SystemWideLogger.PrintAndLog("alert", "Unable to read the certificate store", err)
		return certificates
	}
	for _, file := range files {
		extension := filepath.Ext(file.Name())
		if extension != ".pem" && extension != ".crt" {
			continue
		}
		content, err := os.ReadFile(filepath.Join(CONF_CERT_STORE, file.Name()))
		if err != nil {
			continue
		}
		//The first certificate of the file is the one of the host
		block, _ := pem.Decode(content)
		if block == nil {
			continue
		}
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		certificates = append(certificates, alert.Certificate{
			Name:      strings.TrimSuffix(file.Name(), extension),
			NotBefore: certificate.NotBefore,
			NotAfter:  certificate.NotAfter,
		})
	}
	return certificates
}

// alertOnUptimeCheck reports the result of each uptime check
func alertOnUptimeCheck(record uptime.Record) {
	alertManager.ObserveUpstream(record.Name, record.URL, record.StatusCode)
}

// alertOnScannerBan reports bans of the scan protection
func alertOnScannerBan(detection scanprotect.Detection) {
	if detection.Preview {
		//Not enforced
		return
	}
	alertManager.ScannerBanned(detection.Source, detection.Rule, detection.Host)
}

// alertOnThreat reports critical findings of the threat detection. The others are too often
// false positives, e.g. shipment numbers that look like payment cards
func alertOnThreat(threat threatdetect.Threat) {
	if threat.Critical {
		alertManager.ThreatDetected(threat.ClientIP, threat.Rule, threat.Request.Host, threat.Outgoing)
	}
}

// alertOnLogin reports logins to the management interface
func alertOnLogin(r *http.Request, username string, success bool) {
	if success {
		alertManager.LoginSucceeded(username, managementClientIP(r))
	} else {
		alertManager.LoginFailed(managementClientIP(r))
	}
}

// managementClientIP returns the address of a client of the management interface. The headers
// can be forged, so they are only used for requests of this or another trusted proxy
func managementClientIP(r *http.Request) string {
	address := netutils.GetRequesterIPUntrusted(r)
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	//Every proxy appends the address it got the request from, so only the end of the list is reliable
	for i := len(forwarded) - 1; i >= 0 && isTrustedProxyAddress(address); i-- {
		previous := strings.TrimSpace(forwarded[i])
		if net.ParseIP(previous) == nil {
			break
		}
		address = previous
	}
	return address
}

func isTrustedProxyAddress(address string) bool {
	ip := net.ParseIP(address)
	return ip != nil && (ip.IsLoopback() || (accessController != nil && accessController.IsTrustedProxy(address)))
}

// HandleGetAlerts returns the settings, and the channels without their bot tokens
func HandleGetAlerts(w http.ResponseWriter, r *http.Request) {
	channels := alertManager.Channels()
	for i := range channels {
		channels[i].TelegramBotToken = ""
	}
	js, _ := json.Marshal(struct {
		Settings   alert.Settings
		Channels   []alert.Channel
		Deliveries map[string]alert.Delivery //By the ID of the channel
	}{alertManager.Settings(), channels, alertManager.Deliveries()})
	w.Header().Set("Cache-Control", "no-store")
	utils.SendJSONResponse(w, string(js))
}

// HandleSetAlerts changes the settings. Parameter: settings, as JSON
func HandleSetAlerts(w http.ResponseWriter, r *http.Request) {
	settings := alert.DefaultSettings()
	if err := json.Unmarshal([]byte(r.PostFormValue("settings")), &settings); err != nil {
		utils.SendErrorResponse(w, "settings not given or invalid")
		return
	}
	if err := alertManager.SetSettings(settings); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	//Do not report the next login of the administrator who enabled the alerts
	alertManager.TrustAddress(managementClientIP(r))
	utils.SendOK(w)
}

// HandleSetAlertChannel adds a channel, or changes the one with the same ID. Parameter: channel, as JSON
func HandleSetAlertChannel(w http.ResponseWriter, r *http.Request) {
	channel := alert.Channel{}
	if err := json.Unmarshal([]byte(r.PostFormValue("channel")), &channel); err != nil {
		utils.SendErrorResponse(w, "channel not given or invalid")
		return
	}
	if err := alertManager.SetChannel(channel); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleRemoveAlertChannel removes a channel. Parameter: id
func HandleRemoveAlertChannel(w http.ResponseWriter, r *http.Request) {
	if err := alertManager.RemoveChannel(r.PostFormValue("id")); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleTestAlertChannel sends a test message to a channel and returns the result. Parameter: id
func HandleTestAlertChannel(w http.ResponseWriter, r *http.Request) {
	result, err := alertManager.Test(r.PostFormValue("id"))
	if err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	js, _ := json.Marshal(result)
	utils.SendJSONResponse(w, string(js))
}
