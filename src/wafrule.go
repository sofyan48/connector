package main

/*
	wafrule.go

	API handlers for the custom WAF rules of a proxy host
*/

import (
	"encoding/json"
	"net/http"
	"strings"

	"imuslab.com/zoraxy/mod/dynamicproxy"
	"imuslab.com/zoraxy/mod/dynamicproxy/exploits"
	"imuslab.com/zoraxy/mod/utils"
)

// HandleListWAFRules lists the custom WAF rules of the host given in ep
func HandleListWAFRules(w http.ResponseWriter, r *http.Request) {
	ep, err := utils.GetPara(r, "ep")
	if err != nil {
		utils.SendErrorResponse(w, "Invalid ep given")
		return
	}
	target, err := dynamicProxyRouter.LoadProxy(ep)
	if err != nil {
		utils.SendErrorResponse(w, "Target proxy config not found or could not be loaded")
		return
	}

	rules := target.WAFRules
	if rules == nil {
		rules = []exploits.WAFRule{}
	}
	js, _ := json.Marshal(rules)
	utils.SendJSONResponse(w, string(js))
}

// HandleSetWAFRules replaces all custom WAF rules of the host given in ep.
// rules is a JSON array of exploits.WAFRule
func HandleSetWAFRules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		//The CSRF middleware does not check GET requests
		http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	ep, err := utils.PostPara(r, "ep")
	if err != nil {
		utils.SendErrorResponse(w, "Invalid ep given")
		return
	}
	rulesJSON, err := utils.PostPara(r, "rules")
	if err != nil {
		utils.SendErrorResponse(w, "rules not given")
		return
	}

	rules := []exploits.WAFRule{}
	decoder := json.NewDecoder(strings.NewReader(rulesJSON))
	decoder.DisallowUnknownFields() //Do not drop unsupported Cloud Armor options silently
	if err := decoder.Decode(&rules); err != nil {
		sendWAFRuleError(w, "Invalid rule list given: "+err.Error())
		return
	}
	if err := exploits.ValidateWAFRules(rules); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}

	target, err := dynamicProxyRouter.LoadProxy(ep)
	if err != nil {
		utils.SendErrorResponse(w, "Target proxy config not found or could not be loaded")
		return
	}

	newEndpoint := dynamicproxy.CopyEndpoint(target)
	newEndpoint.WAFRules = rules
	readyEndpoint, err := dynamicProxyRouter.PrepareProxyRoute(newEndpoint)
	if err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}

	//The hostname is unchanged, so this swaps the running endpoint in place
	if err := dynamicProxyRouter.AddProxyRouteToRuntime(readyEndpoint); err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}
	if err := SaveReverseProxyConfig(readyEndpoint); err != nil {
		SystemWideLogger.PrintAndLog("proxy-config", "Unable to save WAF rules", err)
		utils.SendErrorResponse(w, "WAF rules applied but could not be saved to file")
		return
	}
	utils.SendOK(w)
}

// sendWAFRuleError sends a message that can quote the rule, which SendErrorResponse does not escape
func sendWAFRuleError(w http.ResponseWriter, message string) {
	js, _ := json.Marshal(map[string]string{"error": message})
	utils.SendJSONResponse(w, string(js))
}
