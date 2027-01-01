package main

/*
	scanprotect.go

	API handlers for the scan protection, which applies to all proxy hosts
*/

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/scanprotect"
	"github.com/sofyan48/connector/mod/utils"
)

const (
	scanProtectionDBKey = "scanProtection"
	bansSaveInterval    = 5 * time.Second //Limits writes to the disk during an attack
	bansDBKey           = "scanProtectionBans"
)

var savedBansMutex sync.Mutex //Keeps the saved bans in the order of the changes

// saveBans saves all bans for the next start
func saveBans() error {
	savedBansMutex.Lock()
	defer savedBansMutex.Unlock()
	err := sysdb.Write("settings", bansDBKey, dynamicProxyRouter.ScanProtector.Bans())
	if err != nil {
		SystemWideLogger.PrintAndLog("scan-protection", "Unable to save the bans", err)
	}
	return err
}

// saveNewBans saves the bans if there are new automatic ones
func saveNewBans() {
	if dynamicProxyRouter.ScanProtector.TakeBansChanged() {
		saveBans()
	}
}

// startBans restores the saved bans and saves new automatic ones regularly. Those of the
// administrator are saved at once
func startBans() {
	loadBans()
	go func() {
		for range time.Tick(bansSaveInterval) {
			saveNewBans()
		}
	}()
}

func loadBans() {
	if !sysdb.KeyExists("settings", bansDBKey) {
		return
	}
	bans := []scanprotect.Ban{}
	if err := sysdb.Read("settings", bansDBKey, &bans); err != nil {
		SystemWideLogger.PrintAndLog("scan-protection", "Unable to load the saved bans", err)
		return
	}
	dynamicProxyRouter.ScanProtector.RestoreBans(bans)
}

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

// scanBansPage is one page of the bans. The counts are those of all bans, also during a search
type scanBansPage struct {
	utils.Page[scanprotect.Ban]
	Automatic int
	Manual    int
	Permanent int //Part of the manual ones
}

func paginateBans(bans []scanprotect.Ban, query utils.PageQuery) scanBansPage {
	result := scanBansPage{Page: utils.Paginate(bans, query, func(ban scanprotect.Ban) bool {
		return query.Matches(ban.Source, ban.Reason)
	})}
	for _, ban := range bans {
		if ban.Manual {
			result.Manual++
		} else {
			result.Automatic++
		}
		if ban.Expires.IsZero() {
			result.Permanent++
		}
	}
	return result
}

// HandleListScanBans lists the current bans, the latest first. With a page parameter it
// returns a scanBansPage. Optional parameters: page, pageSize, search
func HandleListScanBans(w http.ResponseWriter, r *http.Request) {
	query, paged, err := utils.ParsePageQuery(r)
	if err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}
	bans := dynamicProxyRouter.ScanProtector.Bans()
	var result any = bans
	if paged {
		result = paginateBans(bans, query)
	}
	js, _ := json.Marshal(result)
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
	bans := len(dynamicProxyRouter.ScanProtector.Bans())
	if err := dynamicProxyRouter.ScanProtector.SetSettings(settings); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	message := fmt.Sprintf("Settings changed, enabled: %t, preview: %t", settings.Enabled, settings.Preview)
	if removed := bans - len(dynamicProxyRouter.ScanProtector.Bans()); removed > 0 {
		message += fmt.Sprintf(", %d automatic bans removed", removed)
	}
	SystemWideLogger.PrintAndLog("scan-protection", message, nil)
	//The saved automatic bans of a preview must not be enforced after a restart
	bansErr := saveBans()
	if err := sysdb.Write("settings", scanProtectionDBKey, dynamicProxyRouter.ScanProtector.Settings()); err != nil {
		SystemWideLogger.PrintAndLog("scan-protection", "Unable to save the settings", err)
		utils.SendErrorResponse(w, "Settings applied but could not be saved")
		return
	}
	if bansErr != nil {
		utils.SendErrorResponse(w, "Settings applied but the bans could not be saved")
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
	SystemWideLogger.PrintAndLog("scan-protection", "Unbanned "+source, nil)
	if saveBans() != nil {
		utils.SendErrorResponse(w, "Unbanned, but this could not be saved for the next restart")
		return
	}
	utils.SendOK(w)
}

// HandleBanScanner bans the client given in ip for a number of minutes, or permanently if that is 0.
// Without minutes the duration of the scan protection settings is used. reason is optional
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
	minutes := dynamicProxyRouter.ScanProtector.Settings().BanMinutes
	if value := r.PostFormValue("minutes"); value != "" {
		if minutes, err = strconv.Atoi(value); err != nil {
			utils.SendErrorResponse(w, "The duration is not a whole number of minutes")
			return
		}
	}
	ban, err := dynamicProxyRouter.ScanProtector.BanClient(ip, minutes, r.PostFormValue("reason"))
	if err != nil {
		SystemWideLogger.PrintAndLog("scan-protection", fmt.Sprintf("Unable to ban %q", ip), err)
		utils.SendErrorResponse(w, err.Error())
		return
	}
	until := "permanently"
	if !ban.Expires.IsZero() {
		until = "until " + ban.Expires.Format(time.DateTime)
	}
	SystemWideLogger.PrintAndLog("scan-protection", fmt.Sprintf("Banned %s manually %s: %q", ban.Source, until, ban.Reason), nil)
	if saveBans() != nil {
		utils.SendErrorResponse(w, "Banned, but this could not be saved for the next restart")
		return
	}
	utils.SendOK(w)
}
