package main

/*
	localports.go

	The MCP endpoint and the login page of Connector Auth listen on ports of this
	machine, and proxy hosts make them public. When one of these ports changes, its
	hosts follow, so that nobody has to know that the two belong together.
*/

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"

	"github.com/sofyan48/connector/mod/auth/sso/zorxauth"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
)

// connectLocalPorts must be called after the MCP endpoint and Connector Auth were created
func connectLocalPorts() {
	zorxAuthRouter.SetGatewayPortHooks(zorxauth.GatewayPortHooks{
		Check: func(port int) error {
			if port == mcpServer.Settings().Port {
				return fmt.Errorf("port %d is already used by MCP, choose another one", port)
			}
			return checkPortFree(port)
		},
		Changed: moveLocalHosts,
	})
}

// checkMCPPort returns an error if the MCP endpoint cannot start to listen on a port
func checkMCPPort(port int) error {
	if port == zorxAuthRouter.GatewayPort() {
		return fmt.Errorf("port %d is already used by Connector Auth, choose another one", port)
	}
	return checkPortFree(port)
}

// checkPortFree tries all addresses. Some systems allow to listen on 127.0.0.1 while another
// program listens on all addresses with the same port, and then one of them gets no requests
func checkPortFree(port int) error {
	if port < 1 || port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	for _, address := range []struct{ network, host string }{{"tcp", ""}, {"tcp4", ""}, {"tcp4", "127.0.0.1"}} {
		listener, err := net.Listen(address.network, net.JoinHostPort(address.host, strconv.Itoa(port)))
		if err != nil {
			return fmt.Errorf("port %d cannot be used, choose another one: %w", port, err)
		}
		listener.Close()
	}
	return nil
}

// isLocalOrigin returns whether an upstream is a port of this machine
func isLocalOrigin(origin *loadbalance.Upstream, port int) bool {
	host, originPort, err := net.SplitHostPort(origin.OriginIpOrDomain)
	return err == nil && originPort == strconv.Itoa(port) && (host == "127.0.0.1" || host == "localhost")
}

// moveLocalHosts changes the target of all hosts, also the disabled ones, that lead to a port of this machine
func moveLocalHosts(oldPort int, newPort int) error {
	if oldPort == newPort {
		return nil
	}
	isOld := func(origin *loadbalance.Upstream) bool { return isLocalOrigin(origin, oldPort) }
	hosts := []*dynamicproxy.ProxyEndpoint{}
	dynamicProxyRouter.ProxyEndpoints.Range(func(_, value any) bool {
		if endpoint, ok := value.(*dynamicproxy.ProxyEndpoint); ok &&
			(slices.ContainsFunc(endpoint.ActiveOrigins, isOld) || slices.ContainsFunc(endpoint.InactiveOrigins, isOld)) {
			hosts = append(hosts, endpoint)
		}
		return true
	})
	if len(hosts) == 0 {
		return nil
	}

	var failed error
	for _, host := range hosts {
		if err := moveLocalHost(host.Clone(), isOld, newPort); err != nil {
			failed = errors.Join(failed, fmt.Errorf("the port was changed, but the host %s still leads to port %d: %w", host.RootOrMatchingDomain, oldPort, err))
			continue
		}
		SystemWideLogger.PrintAndLog("proxy-config", fmt.Sprintf("%s now leads to port %d instead of %d", host.RootOrMatchingDomain, newPort, oldPort), nil)
	}
	loadBalancer.ResetSessions()
	UpdateUptimeMonitorTargets()
	return failed
}

// moveLocalHost needs a copy, as requests may use the running host
func moveLocalHost(host *dynamicproxy.ProxyEndpoint, isOld func(*loadbalance.Upstream) bool, newPort int) error {
	for _, origins := range [][]*loadbalance.Upstream{host.ActiveOrigins, host.InactiveOrigins} {
		for _, origin := range origins {
			if isOld(origin) {
				name, _, _ := net.SplitHostPort(origin.OriginIpOrDomain)
				origin.OriginIpOrDomain = net.JoinHostPort(name, strconv.Itoa(newPort))
			}
		}
	}
	prepared, err := dynamicProxyRouter.PrepareProxyRoute(host)
	if err != nil {
		return err
	}
	if err := SaveReverseProxyConfig(prepared); err != nil {
		return err
	}
	return dynamicProxyRouter.AddProxyRouteToRuntime(prepared)
}
