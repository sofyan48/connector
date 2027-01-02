package main

/*
	secevents.go

	API handlers and storage of the security events
*/

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/eventai"
	"github.com/sofyan48/connector/mod/utils"
)

const (
	securityEventsTable        = "securityevents"
	securityEventsSaveInterval = 5 * time.Minute //Limits writes to the disk during an attack
	clientNameTimeout          = 1500 * time.Millisecond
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

// HandleListSecurityEvents returns one page of the events, the last seen first, and a summary of
// all events, which does not depend on the filters.
// Optional parameters: page, pageSize, type, severity, action, search
func HandleListSecurityEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	paging, paged, err := utils.ParsePageQuery(r)
	if err != nil {
		utils.SendErrorResponse(w, err.Error())
		return
	}
	if !paged {
		paging.Page, paging.PageSize = 1, utils.DefaultPageSize
	}
	result := dynamicProxyRouter.SecurityEvents.Query(secevents.Filter{
		Type:     secevents.Type(query.Get("type")),
		Severity: secevents.Severity(query.Get("severity")),
		Action:   secevents.Action(query.Get("action")),
		Search:   strings.TrimSpace(query.Get("search")),
	}, paging.Page, paging.PageSize)
	banned := map[string]bool{}
	banProblems := map[string]string{}
	analyses := map[uint64]eventai.Result{}
	analyzing := map[uint64]bool{}
	for _, event := range result.Events {
		if analysis, ok := eventAnalyzer.Result(&event); ok {
			analyses[event.ID] = analysis
		}
		if eventAnalyzer.Running(&event) {
			analyzing[event.ID] = true
		}
		isBanned, err := dynamicProxyRouter.ScanProtector.BanState(event.IP)
		if err != nil {
			banProblems[event.IP] = err.Error()
		} else if isBanned {
			banned[event.IP] = true
		}
	}
	summary := dynamicProxyRouter.SecurityEvents.Summary()
	bannedClients := 0
	for _, ip := range summary.ClientIPs {
		if isBanned, _ := dynamicProxyRouter.ScanProtector.BanState(ip); isBanned {
			bannedClients++
		}
	}
	js, _ := json.Marshal(struct {
		secevents.Page
		Banned      map[string]bool   //Clients of this page that are banned now
		BanProblems map[string]string //Why clients of this page cannot be banned

		Summary       secevents.Summary
		BannedClients int //Clients of the summary that are banned now

		AIEnabled bool
		Analyses  map[uint64]eventai.Result //By the ID of the events of this page
		Analyzing map[uint64]bool           //Events of this page that are being analyzed now
	}{result, banned, banProblems, summary, bannedClients, eventAnalyzer.Settings().Enabled, analyses, analyzing})
	utils.SendJSONResponse(w, string(js))
}

// HandleGetSecurityEvent returns the event with the given id, and what is known about its client now
func HandleGetSecurityEvent(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseUint(r.URL.Query().Get("id"), 10, 64)
	event, ok := dynamicProxyRouter.SecurityEvents.Get(id)
	if !ok {
		utils.SendErrorResponse(w, "This event does not exist anymore")
		return
	}

	//Names such as crawl-66-249-66-1.googlebot.com tell who runs the client
	ctx, cancel := context.WithTimeout(r.Context(), clientNameTimeout)
	defer cancel()
	names, _ := net.DefaultResolver.LookupAddr(ctx, event.IP)
	hostname := ""
	if len(names) > 0 {
		hostname = strings.TrimSuffix(names[0], ".")
	}
	banProblem := ""
	banned, err := dynamicProxyRouter.ScanProtector.BanState(event.IP)
	if err != nil {
		banProblem = err.Error()
	}
	var analysis *eventai.Result
	if result, ok := eventAnalyzer.Result(&event); ok {
		analysis = &result
	}
	js, _ := json.Marshal(struct {
		Event      secevents.Event
		Hostname   string //Set by the owner of the address, so it can be wrong
		Banned     bool
		BanProblem string //Why the client cannot be banned, empty if it can

		AIEnabled bool
		Analysis  *eventai.Result //nil if the event was not analyzed
		Analyzing bool
	}{event, hostname, banned, banProblem, eventAnalyzer.Settings().Enabled, analysis, eventAnalyzer.Running(&event)})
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
	eventAnalyzer.Clear()
	saveSecurityEvents()
	utils.SendOK(w)
}
