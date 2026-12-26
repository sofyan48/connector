package main

/*
	scanprotect.go

	API handlers for the scan protection, which applies to all proxy hosts
*/

import (
	"encoding/json"
	"net/http"

	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/utils"
)

const scanProtectionDBKey = "scanProtection"

// loadScanProtectionSettings applies the saved settings to the router
func loadScanProtectionSettings() {
	if !sysdb.KeyExists("settings", scanProtectionDBKey) {
		return
	}
	settings := scanprotect.DefaultSettings()
	err := sysdb.Read("settings", scanProtectionDBKey, &settings)
	if err == nil {
		err = dynamicProxyRouter.ScanProtector.SetSettings(settings)
	}
	if err != nil {
		SystemWideLogger.PrintAndLog("scan-protection", "Unable to load the settings, scan protection is off", err)
	}
}

// HandleGetScanProtection returns the settings
func HandleGetScanProtection(w http.ResponseWriter, r *http.Request) {
	js, _ := json.Marshal(struct {
		Settings         scanprotect.Settings
		BuiltinBaitPaths []string
	}{
		Settings:         dynamicProxyRouter.ScanProtector.Settings(),
		BuiltinBaitPaths: scanprotect.BuiltinBaitPaths(),
	})
	utils.SendJSONResponse(w, string(js))
}

// HandleListScanBans lists the current bans, the latest first
func HandleListScanBans(w http.ResponseWriter, r *http.Request) {
	bans := dynamicProxyRouter.ScanProtector.Bans()
	if sendPageOf(w, r, func() []scanprotect.Ban { return bans }, func(query utils.PageQuery, ban scanprotect.Ban) bool {
		return query.Matches(ban.Source, ban.Reason)
	}) {
		return
	}
	js, _ := json.Marshal(bans)
	utils.SendJSONResponse(w, string(js))
}

// HandleSetScanProtection replaces the settings. settings is a JSON object of scanprotect.Settings
func HandleSetScanProtection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		//The CSRF middleware does not check GET requests
		http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	settingsJSON, err := utils.PostPara(r, "settings")
	if err != nil {
		utils.SendErrorResponse(w, "settings not given")
		return
	}
	settings := scanprotect.DefaultSettings()
	if err := json.Unmarshal([]byte(settingsJSON), &settings); err != nil {
		sendWAFRuleError(w, "Invalid settings given: "+err.Error())
		return
	}
	if err := dynamicProxyRouter.ScanProtector.SetSettings(settings); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	if err := sysdb.Write("settings", scanProtectionDBKey, dynamicProxyRouter.ScanProtector.Settings()); err != nil {
		SystemWideLogger.PrintAndLog("scan-protection", "Unable to save the settings", err)
		utils.SendErrorResponse(w, "Settings applied but could not be saved")
		return
	}
	utils.SendOK(w)
}

// HandleUnbanScanner lifts the ban of a source listed by HandleGetScanProtection
func HandleUnbanScanner(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	source, err := utils.PostPara(r, "source")
	if err != nil {
		utils.SendErrorResponse(w, "source not given")
		return
	}
	if !dynamicProxyRouter.ScanProtector.Unban(source) {
		utils.SendErrorResponse(w, "This source is not banned")
		return
	}
	utils.SendOK(w)
}

// HandleBanScanner bans the client given in ip, with the duration of the scan protection settings
func HandleBanScanner(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	ip, err := utils.PostPara(r, "ip")
	if err != nil {
		utils.SendErrorResponse(w, "ip not given")
		return
	}
	if err := dynamicProxyRouter.ScanProtector.BanClient(ip); err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}
	SystemWideLogger.PrintAndLog("scan-protection", "Banned "+ip+" manually", nil)
	utils.SendOK(w)
}
