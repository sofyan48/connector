package dynamicproxy

import (
	"net/http"

	"github.com/sofyan48/connector/mod/dynamicproxy/exploits"
	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
)

// beginThreatInspection lets the threat detection follow the request, if it is enabled on the host.
// clean is the result of handleExploitDetection for the same request.
// The returned request replaces the given one, finish has to be called after it was handled
func (router *Router) beginThreatInspection(r *http.Request, sep *ProxyEndpoint, clean exploits.CleanSets) (inspected *http.Request, finish func()) {
	if router.threatDetector == nil || sep == nil || !sep.ThreatDetection.Enabled() {
		return r, func() {}
	}
	inspected, inspection := router.threatDetector.Begin(r, router.GetClientIPForEndpoint(r, sep), sep.ThreatDetection, clean)
	return inspected, inspection.Finish
}

// handleThreat is called when the threat detection found something
func (router *Router) handleThreat(threat threatdetect.Threat) {
	event := secevents.Event{
		Type:     secevents.TypeThreat,
		Severity: secevents.SeverityMedium,
		Action:   secevents.ActionPreview,
		Rule:     threat.Rule,
		Detail:   threat.Detail,
		Samples:  []secevents.Sample{{Request: threat.Sent, Response: threat.Response, Findings: threat.Findings}},
	}
	if threat.Outgoing {
		event.Type = secevents.TypeDataLeak
	}
	if threat.Critical {
		event.Severity = secevents.SeverityHigh
	}
	if threat.Ban && router.ScanProtector.BanAttacker(threat.Rule+" on "+threat.Request.Host+" ("+threat.Detail+")", scanprotect.Detection{
		Rule: "Threat detection", ClientIP: threat.ClientIP, Host: threat.Request.Host, Request: threat.Request}) {
		event.Action = secevents.ActionBanned
	}
	router.recordSecurityEvent(threat.Request, threat.Request.Host, threat.ClientIP, event)
	if threat.Probe != "" {
		router.ScanProtector.ObserveAttack(threat.Request, threat.Request.Host, threat.ClientIP, threat.Probe)
	}
	if router.Option.OnThreat != nil {
		router.Option.OnThreat(threat)
	}
}

func (router *Router) logThreatDetection(message string, err error) {
	if router.Option != nil && router.Option.Logger != nil {
		router.Option.Logger.PrintAndLog("threat-detection", message, err)
	}
}
