package main

/*
	secevents.go

	API handlers and storage of the security events
*/

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/utils"
)

const (
	securityEventsTable        = "securityevents"
	securityEventsPageSize     = 20
	securityEventsSaveInterval = 5 * time.Minute //Limits writes to the disk during an attack
)

// startSecurityEvents restores the saved events and saves new ones regularly
func startSecurityEvents() {
	sysdb.NewTable(securityEventsTable)
	if sysdb.KeyExists(securityEventsTable, "events") {
		events := []secevents.Event{}
		if err := sysdb.Read(securityEventsTable, "events", &events); err != nil {
			SystemWideLogger.PrintAndLog("security-events", "Unable to load the saved events", err)
		}
		dynamicProxyRouter.SecurityEvents.Load(events)
	}
	go func() {
		for range time.Tick(securityEventsSaveInterval) {
			saveSecurityEvents()
		}
	}()
}

func saveSecurityEvents() {
	events, changed := dynamicProxyRouter.SecurityEvents.Snapshot()
	if !changed {
		return
	}
	if err := sysdb.Write(securityEventsTable, "events", events); err != nil {
		SystemWideLogger.PrintAndLog("security-events", "Unable to save the events", err)
	}
}

// HandleListSecurityEvents returns one page of the events, the last seen first.
// Optional parameters: page, type, severity, action, search
func HandleListSecurityEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, err := strconv.Atoi(query.Get("page"))
	if err != nil {
		page = 1
	}
	js, _ := json.Marshal(dynamicProxyRouter.SecurityEvents.Query(secevents.Filter{
		Type:     secevents.Type(query.Get("type")),
		Severity: secevents.Severity(query.Get("severity")),
		Action:   secevents.Action(query.Get("action")),
		Search:   strings.TrimSpace(query.Get("search")),
	}, page, securityEventsPageSize))
	utils.SendJSONResponse(w, string(js))
}

// HandleClearSecurityEvents removes all recorded events
func HandleClearSecurityEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		//The CSRF middleware does not check GET requests
		http.Error(w, "405 - Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	dynamicProxyRouter.SecurityEvents.Clear()
	saveSecurityEvents()
	utils.SendOK(w)
}
