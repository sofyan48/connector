package main

/*
	mcp.go

	Startup and API handlers of the MCP endpoint, see mcptools.go for its tools
*/

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/sofyan48/connector/mod/apitoken"
	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/mcpserver"
	"github.com/sofyan48/connector/mod/utils"
)

// startMCPServer must be called after the proxy router is ready
func startMCPServer() {
	mcpServer = mcpserver.New(mcpserver.Options{
		Database: sysdb,
		Logger:   SystemWideLogger,
		Version:  SYSTEM_VERSION,
		Register: registerMCPTools,
		SSO:      zorxAuthRouter,
	})
	zorxAuthRouter.SetAuthorizeHandler(mcpServer.ServeAuthorize)
	connectLocalPorts()
	mcpServer.Start()
}

// postOnly wraps handlers that change something. The CSRF middleware does not check GET requests
func postOnly(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		handler(w, r)
	}
}

// proxiesToLocalPort returns whether an enabled host sends its visitors to a port of this machine
func proxiesToLocalPort(endpoint *dynamicproxy.ProxyEndpoint, port int) bool {
	return !endpoint.Disabled && slices.ContainsFunc(endpoint.ActiveOrigins, func(origin *loadbalance.Upstream) bool {
		return isLocalOrigin(origin, port)
	})
}

// mcpHosts returns the domains of the hosts that make the MCP endpoint public
func mcpHosts(port int) []string {
	hosts := []string{}
	dynamicProxyRouter.ProxyEndpoints.Range(func(_, value any) bool {
		if endpoint, ok := value.(*dynamicproxy.ProxyEndpoint); ok && proxiesToLocalPort(endpoint, port) {
			hosts = append(hosts, endpoint.RootOrMatchingDomain)
		}
		return true
	})
	slices.Sort(hosts)
	return hosts
}

// HandleGetMCP returns the settings, the state and the tokens without their secrets
func HandleGetMCP(w http.ResponseWriter, r *http.Request) {
	settings := mcpServer.Settings()
	running, lastError := mcpServer.Status()
	authorizeURL, _ := zorxAuthRouter.AuthorizeURL()
	js, _ := json.Marshal(struct {
		Settings mcpserver.Settings
		Path     string
		Running  bool
		Error    string
		Tokens   []apitoken.Info
		Hosts    []string //Proxy hosts that lead to the endpoint

		ClientID     string
		AuthorizeURL string //Empty if ZorxAuth is not set up
		Connections  []mcpserver.GrantInfo
	}{settings, mcpserver.EndpointPath, running, lastError, mcpServer.Tokens(), mcpHosts(settings.Port),
		mcpServer.ClientID(), authorizeURL, mcpServer.Connections()})
	utils.SendJSONResponse(w, string(js))
}

// HandleSetMCP changes the settings. Parameters: enabled, port, mask,
// oauth and publicURL (needed with oauth). The hosts of the endpoint follow if the port changes
func HandleSetMCP(w http.ResponseWriter, r *http.Request) {
	enabled, err := utils.PostBool(r, "enabled")
	if err != nil {
		utils.SendErrorResponse(w, "enabled not given or invalid")
		return
	}
	port, err := utils.PostInt(r, "port")
	if err != nil {
		utils.SendErrorResponse(w, "port not given or invalid")
		return
	}
	mask, err := utils.PostBool(r, "mask")
	if err != nil {
		utils.SendErrorResponse(w, "mask not given or invalid")
		return
	}
	oauth, err := utils.PostBool(r, "oauth")
	if err != nil {
		utils.SendErrorResponse(w, "oauth not given or invalid")
		return
	}
	oldPort := mcpServer.Settings().Port
	if running, _ := mcpServer.Status(); enabled && (!running || port != oldPort) {
		if err := checkMCPPort(port); err != nil {
			sendWAFRuleError(w, err.Error())
			return
		}
	}
	err = mcpServer.SetSettings(mcpserver.Settings{
		Enabled:       enabled,
		Port:          port,
		MaskClientIPs: mask,
		OAuth: mcpserver.OAuthSettings{
			Enabled:   oauth,
			PublicURL: r.PostFormValue("publicURL"),
		},
	})
	if err == nil {
		err = moveLocalHosts(oldPort, port)
	}
	if err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleCreateMCPToken returns a new token, which is shown only once. Parameters: name, days (0 for no expiry)
func HandleCreateMCPToken(w http.ResponseWriter, r *http.Request) {
	name, err := utils.PostPara(r, "name")
	if err != nil {
		utils.SendErrorResponse(w, "name not given")
		return
	}
	days, err := utils.PostInt(r, "days")
	if err != nil {
		utils.SendErrorResponse(w, "days not given or invalid")
		return
	}
	token, err := mcpServer.CreateToken(name, days)
	if err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	js, _ := json.Marshal(map[string]string{"Token": token})
	utils.SendJSONResponse(w, string(js))
}

// HandleRevokeMCPToken makes a token unusable. Parameter: id
func HandleRevokeMCPToken(w http.ResponseWriter, r *http.Request) {
	id, err := utils.PostPara(r, "id")
	if err != nil {
		utils.SendErrorResponse(w, "id not given")
		return
	}
	if err := mcpServer.RevokeToken(id); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleRevokeMCPConnection makes all tokens of an OAuth connection unusable. Parameter: id
func HandleRevokeMCPConnection(w http.ResponseWriter, r *http.Request) {
	id, err := utils.PostPara(r, "id")
	if err != nil {
		utils.SendErrorResponse(w, "id not given")
		return
	}
	if err := mcpServer.RevokeConnection(id); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}
