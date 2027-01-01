package dynamicproxy

import (
	"errors"
	"net/http"
	"strings"
)

/*
	loopguard.go

	Ends requests that Connector forwards to itself again and again, because hosts
	point to each other or to Connector. One such request would use up all memory.
*/

// loopHeader lists the proxies that forwarded a request, see RFC 8586
const loopHeader = "Cdn-Loop"

// maxForwards is how often one request can pass through this Connector. Some setups need more
// than one, such as an application behind a host that calls another host
const maxForwards = 10

// endForwardingLoop counts how often the request was forwarded by this Connector. Return true
// if it was too often, the request is answered then
func (h *ProxyHandler) endForwardingLoop(w http.ResponseWriter, r *http.Request, target *ProxyEndpoint) bool {
	token := "connector-" + h.Parent.Option.HostUUID
	previous := strings.Join(r.Header.Values(loopHeader), ", ")
	forwards := 0
	for entry := range strings.SplitSeq(previous, ",") {
		if strings.TrimSpace(entry) == token {
			forwards++
		}
	}
	if forwards >= maxForwards {
		http.Error(w, "508 - Loop Detected: the upstream of this host leads back to the host", http.StatusLoopDetected)
		h.Parent.Option.Logger.PrintAndLog("proxy", "Stopped a request that was forwarded in a loop, check the upstream of "+target.RootOrMatchingDomain, errors.New("loop detected"))
		h.Parent.logRequest(r, false, http.StatusLoopDetected, "host-http", r.Host, "", target)
		return true
	}
	if previous != "" {
		token = previous + ", " + token
	}
	r.Header.Set(loopHeader, token)
	return false
}
