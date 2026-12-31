package main

/*
	threatdetect.go

	API handlers for the threat detection of a proxy host
*/

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/threatdetect"
	"github.com/sofyan48/connector/mod/utils"
)

// loadThreatDetectionTarget returns the host with this name, / is the default site
func loadThreatDetectionTarget(ep string) (*dynamicproxy.ProxyEndpoint, error) {
	if ep == "/" && dynamicProxyRouter.Root != nil {
		return dynamicProxyRouter.Root, nil
	}
	return dynamicProxyRouter.LoadProxy(ep)
}

// HandleGetThreatDetection returns the threatdetect.Config of the host given in ep
func HandleGetThreatDetection(w http.ResponseWriter, r *http.Request) {
	ep, err := utils.GetPara(r, "ep")
	if err != nil {
		utils.SendErrorResponse(w, "Invalid ep given")
		return
	}
	target, err := loadThreatDetectionTarget(ep)
	if err != nil {
		utils.SendErrorResponse(w, "Target proxy config not found or could not be loaded")
		return
	}
	js, _ := json.Marshal(target.ThreatDetection.Normalized())
	utils.SendJSONResponse(w, string(js))
}

// HandleSetThreatDetection replaces the settings of the host given in ep. config is a JSON
// object of threatdetect.Config
func HandleSetThreatDetection(w http.ResponseWriter, r *http.Request) {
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
	configJSON, err := utils.PostPara(r, "config")
	if err != nil {
		utils.SendErrorResponse(w, "config not given")
		return
	}
	config := threatdetect.Config{}
	decoder := json.NewDecoder(strings.NewReader(configJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		sendWAFRuleError(w, "Invalid config given: "+err.Error())
		return
	}
	config = config.Normalized()
	if err := config.Validate(); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}

	target, err := loadThreatDetectionTarget(ep)
	if err != nil {
		utils.SendErrorResponse(w, "Target proxy config not found or could not be loaded")
		return
	}
	newEndpoint := dynamicproxy.CopyEndpoint(target)
	newEndpoint.ThreatDetection = config
	readyEndpoint, err := dynamicProxyRouter.PrepareProxyRoute(newEndpoint)
	if err == nil {
		//Swaps the running endpoint in place
		if target.ProxyType == dynamicproxy.ProxyTypeRoot {
			err = dynamicProxyRouter.SetProxyRouteAsRoot(readyEndpoint)
		} else {
			err = dynamicProxyRouter.AddProxyRouteToRuntime(readyEndpoint)
		}
	}
	if err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}
	if err := SaveReverseProxyConfig(readyEndpoint); err != nil {
		SystemWideLogger.PrintAndLog("proxy-config", "Unable to save the threat detection settings", err)
		utils.SendErrorResponse(w, "Settings applied but could not be saved to file")
		return
	}
	utils.SendOK(w)
}
