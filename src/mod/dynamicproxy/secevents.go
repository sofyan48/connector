package dynamicproxy

import (
	"net"
	"net/http"
	"strings"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
)

// recordSecurityEvent adds a detection to the security events, with the details of the request filled in
func (router *Router) recordSecurityEvent(r *http.Request, host string, clientIP string, event secevents.Event) {
	event.IP = clientIP
	event.Host = strings.Split(host, ":")[0]
	event.Method = r.Method
	event.Path = r.URL.Path
	event.UserAgent = r.UserAgent()
	if len(event.Samples) == 0 {
		event.Samples = []secevents.Sample{{Request: exploits.DescribeRequest(r, nil)}}
	}
	if request := event.Samples[0].Request; request != nil {
		if address, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && address != clientIP {
			//A copy, the detections of a request share it
			withAddress := *request
			withAddress.Connected = address
			event.Samples[0].Request = &withAddress
		}
	}
	router.SecurityEvents.Record(event)
}

// handleScannerBan is called when the scan protection bans a client
func (router *Router) handleScannerBan(detection scanprotect.Detection) {
	if router.Option.Logger != nil {
		router.Option.Logger.PrintAndLog("scan-protection", detection.Message, nil)
	}
	action := secevents.ActionBanned
	if detection.Preview {
		action = secevents.ActionPreview
	}
	router.recordSecurityEvent(detection.Request, detection.Host, detection.ClientIP, secevents.Event{
		Type:     secevents.TypeScan,
		Severity: secevents.SeverityHigh,
		Action:   action,
		Rule:     detection.Rule,
		Detail:   detection.Reason,
	})
	if router.Option.OnScannerBan != nil {
		router.Option.OnScannerBan(detection)
	}
}

// resolveCountryCode returns the uppercase ISO code of the country of an IP address, empty if unknown
func (router *Router) resolveCountryCode(ip string) string {
	if router.Option.GeodbStore == nil {
		return ""
	}
	countryInfo, err := router.Option.GeodbStore.ResolveCountryCodeFromIP(ip)
	if err != nil {
		return ""
	}
	return strings.ToUpper(countryInfo.CountryIsoCode)
}
