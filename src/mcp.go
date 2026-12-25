package main

/*
	mcp.go

	Startup and API handlers of the MCP endpoint, see mcptools.go for its tools
*/

import (
	"encoding/json"
	"net/http"

	"imuslab.com/zoraxy/mod/apitoken"
	"imuslab.com/zoraxy/mod/mcpserver"
	"imuslab.com/zoraxy/mod/utils"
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

// HandleGetMCP returns the settings, the state and the tokens without their secrets
func HandleGetMCP(w http.ResponseWriter, r *http.Request) {
	running, lastError := mcpServer.Status()
	authorizeURL, _ := zorxAuthRouter.AuthorizeURL()
	js, _ := json.Marshal(struct {
		Settings mcpserver.Settings
		Path     string
		Running  bool
		Error    string
		Tokens   []apitoken.Info

		ClientID     string
		AuthorizeURL string //Empty if ZorxAuth is not set up
		Connections  []mcpserver.GrantInfo
	}{mcpServer.Settings(), mcpserver.EndpointPath, running, lastError, mcpServer.Tokens(),
		mcpServer.ClientID(), authorizeURL, mcpServer.Connections()})
	utils.SendJSONResponse(w, string(js))
}

// HandleSetMCP changes the settings. Parameters: enabled, port, mask,
// oauth, publicURL (needed with oauth) and users, a JSON array of ZorxAuth user IDs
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
	userIDs := []string{}
	if err := json.Unmarshal([]byte(r.PostFormValue("users")), &userIDs); err != nil {
		utils.SendErrorResponse(w, "users not given or invalid")
		return
	}
	err = mcpServer.SetSettings(mcpserver.Settings{
		Enabled:       enabled,
		Port:          port,
		MaskClientIPs: mask,
		OAuth: mcpserver.OAuthSettings{
			Enabled:   oauth,
			PublicURL: r.PostFormValue("publicURL"),
			UserIDs:   userIDs,
		},
	})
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
