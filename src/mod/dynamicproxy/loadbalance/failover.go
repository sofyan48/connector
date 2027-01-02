package loadbalance

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

/*
	Failover

	Picks another origin for a request whose origin could not be reached. The uptime
	monitor only finds out at its next check, which can take minutes.
*/

// unreachableCooldown is how long an upstream is avoided after a failed connection. This is
// the interval in which the uptime monitor checks an offline target
const unreachableCooldown = 30 * time.Second

// MarkUnreachable makes other upstreams preferred for a short time. Unlike the online state
// of the uptime monitor, it never leaves a host without an upstream
func (u *Upstream) MarkUnreachable() {
	u.unreachableUntil.Store(time.Now().Add(unreachableCooldown).UnixNano())
}

func (u *Upstream) recentlyUnreachable() bool {
	return time.Now().UnixNano() < u.unreachableUntil.Load()
}

// preferReachable leaves out the upstreams that could not be reached a moment ago, unless
// there are no others
func preferReachable(upstreams []*Upstream) []*Upstream {
	reachable := []*Upstream{}
	for _, upstream := range upstreams {
		if !upstream.recentlyUnreachable() {
			reachable = append(reachable, upstream)
		}
	}
	if len(reachable) == 0 {
		return upstreams
	}
	return reachable
}

// FailoverOrigins returns the online origins that were not tried yet for a request
func (m *RouteManager) FailoverOrigins(origins []*Upstream, tried []*Upstream, disableAutoFallback bool) []*Upstream {
	if disableAutoFallback {
		return nil
	}
	remaining := []*Upstream{}
	for _, origin := range origins {
		if !slices.Contains(tried, origin) && m.IsTargetOnline(origin.OriginIpOrDomain) {
			remaining = append(remaining, origin)
		}
	}
	return remaining
}

// PickFailover picks one of the origins returned by FailoverOrigins, like for any other request. A sticky session moves to it
func (m *RouteManager) PickFailover(w http.ResponseWriter, r *http.Request, remaining []*Upstream, algorithm string, useStickySession bool) (*Upstream, error) {
	if len(remaining) == 0 {
		return nil, errors.New("no other upstream is available for origin: " + r.Host)
	}
	return m.GetRequestUpstreamTarget(w, r, remaining, algorithm, useStickySession, false)
}

// removeSessionCookie drops a sticky session cookie that was not sent yet
func removeSessionCookie(header http.Header) {
	cookies := slices.DeleteFunc(header.Values("Set-Cookie"), func(cookie string) bool {
		return strings.HasPrefix(cookie, STICKY_SESSION_NAME+"=")
	})
	if len(cookies) == 0 {
		header.Del("Set-Cookie")
		return
	}
	header["Set-Cookie"] = cookies
}
