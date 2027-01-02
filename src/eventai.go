package main

/*
	eventai.go

	Startup and API handlers of the AI analysis of security events, see mod/eventai
*/

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/sofyan48/connector/mod/eventai"
	"github.com/sofyan48/connector/mod/utils"
)

// startEventAI only loads the settings, nothing is sent until an administrator asks for it
func startEventAI() {
	eventAnalyzer = eventai.New(eventai.Options{
		Database: sysdb,
		Logger:   SystemWideLogger,
		MaskIP:   mcpMaskIP,
	})
}

// HandleGetEventAI returns the settings without the API key, and what can be selected
func HandleGetEventAI(w http.ResponseWriter, r *http.Request) {
	settings := eventAnalyzer.Settings()
	hasKey := settings.APIKey != ""
	settings.APIKey = ""
	js, _ := json.Marshal(struct {
		Settings  eventai.Settings
		HasKey    bool
		Languages []string
	}{settings, hasKey, eventai.Languages})
	w.Header().Set("Cache-Control", "no-store")
	utils.SendJSONResponse(w, string(js))
}

// HandleSetEventAI changes the settings. Parameter: settings, as JSON. An empty APIKey keeps the
// current one, unless BaseURL changes
func HandleSetEventAI(w http.ResponseWriter, r *http.Request) {
	settings := eventai.DefaultSettings()
	if err := json.Unmarshal([]byte(r.PostFormValue("settings")), &settings); err != nil {
		utils.SendErrorResponse(w, "settings not given or invalid")
		return
	}
	if err := eventAnalyzer.SetSettings(settings); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleRemoveEventAIKey deletes the API key, which turns the analysis off
func HandleRemoveEventAIKey(w http.ResponseWriter, r *http.Request) {
	if err := eventAnalyzer.RemoveKey(); err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	utils.SendOK(w)
}

// HandleAnalyzeSecurityEvent sends an event to the model and returns the result. Parameter: id
func HandleAnalyzeSecurityEvent(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseUint(r.PostFormValue("id"), 10, 64)
	event, ok := dynamicProxyRouter.SecurityEvents.Get(id)
	if !ok {
		utils.SendErrorResponse(w, "This event does not exist anymore")
		return
	}
	result, err := eventAnalyzer.Analyze(&event)
	if err != nil {
		sendWAFRuleError(w, err.Error())
		return
	}
	js, _ := json.Marshal(result)
	utils.SendJSONResponse(w, string(js))
}
