package zorxauth

/*
	loginlimit.go

	Limits login attempts per client. Usually the gateway is behind a proxy host of
	this Connector, so all connections come from this machine.
*/

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sofyan48/connector/mod/netutils"
)

// The gateway server closes connections after 15 seconds, the delay has to be shorter
const maxLoginFailureDelay = 10 * time.Second

// isOwnAddress returns true if the address belongs to this machine
func isOwnAddress(addr netip.Addr) bool {
	if addr.IsLoopback() {
		return true
	}
	interfaceAddrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, interfaceAddr := range interfaceAddrs {
		if prefix, err := netip.ParsePrefix(interfaceAddr.String()); err == nil && prefix.Addr().Unmap() == addr {
			return true
		}
	}
	return false
}

// loginClient returns what login attempts are counted by: an IPv4 address or an IPv6 /64 network.
//
// Only the last entry of X-Forwarded-For is used, and only if the connection comes from
// this machine. The proxy appends it, everything before it can be forged by the client
func loginClient(r *http.Request) string {
	peer := netutils.GetRequesterIPUntrusted(r)
	addr, err := netip.ParseAddr(peer)
	if err != nil {
		return peer
	}
	addr = addr.Unmap()
	if forwarded := r.Header.Values("X-Forwarded-For"); len(forwarded) > 0 && isOwnAddress(addr) {
		last := forwarded[len(forwarded)-1]
		last = strings.TrimSpace(last[strings.LastIndex(last, ",")+1:])
		if client, err := netip.ParseAddr(last); err == nil {
			addr = client.Unmap()
		}
	}
	if addr.Is6() {
		if prefix, err := addr.WithZone("").Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return addr.String()
}

// loginFailureDelay doubles from 100ms with each consecutive failure
func loginFailureDelay(failures int64) time.Duration {
	if failures < 1 {
		return 0
	}
	if failures > 8 {
		return maxLoginFailureDelay
	}
	return min(100*time.Millisecond<<(failures-1), maxLoginFailureDelay)
}

// allowLoginAttempt counts an attempt and returns false if there were too many in this minute
func (ar *AuthRouter) allowLoginAttempt(client string) bool {
	counter, _ := ar.loginAttemptCounter.LoadOrStore(client, new(int64))
	attempts := atomic.AddInt64(counter.(*int64), 1)
	return !ar.Options.EnableRateLimit || ar.Options.RateLimitPerIp <= 0 || attempts <= int64(ar.Options.RateLimitPerIp)
}

// delayFailedLogin counts a wrong password or 2FA code and waits before it is answered
func (ar *AuthRouter) delayFailedLogin(client string) {
	counter, _ := ar.loginFailureCounter.LoadOrStore(client, new(int64))
	failures := atomic.AddInt64(counter.(*int64), 1)
	if ar.Options.UseExpotentialBackoff {
		time.Sleep(loginFailureDelay(failures))
	}
}

// startLoginRateLimitTicker resets the attempts and lowers the failures every minute
func (ar *AuthRouter) startLoginRateLimitTicker() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ar.rateLimitResetStop:
			return
		case <-ticker.C:
			ar.resetLoginCounters()
		}
	}
}

func (ar *AuthRouter) resetLoginCounters() {
	ar.loginAttemptCounter.Clear()
	ar.loginFailureCounter.Range(func(client, value any) bool {
		counter := value.(*int64)
		failures := atomic.LoadInt64(counter) / 2
		if failures == 0 {
			ar.loginFailureCounter.Delete(client)
		} else {
			atomic.StoreInt64(counter, failures)
		}
		return true
	})
}
