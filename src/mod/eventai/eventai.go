package eventai

/*
	eventai.go

	Lets a language model judge a security event: what the client tried, if it may
	have worked, and what to do next. An event is only sent when the administrator
	asks for it, never on its own, as it usually leaves this machine and can cost money.

	The model has no tools and its answer changes nothing, it is only shown. What is
	sent is in prompt.go, the request to the API in client.go.
*/

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
	"github.com/sofyan48/connector/mod/info/logger"
)

const (
	tableName = "eventai"
	logTitle  = "event-ai"

	maxResults      = 200 //The oldest results are dropped above this
	maxRunning      = 3   //Analyses at the same time
	maxItems        = 6   //Entries of a list in a result
	maxModelName    = 200
	maxLoggedAnswer = 500             //Characters of an answer that cannot be used
	analysisTimeout = 3 * time.Minute //A model on the own hardware can be slow
	checkTimeout    = time.Minute     //It may have to be loaded first
)

// DefaultBaseURL is the API of OpenAI
const DefaultBaseURL = "https://api.openai.com/v1"

// Languages of the answer, the first one is the default
var Languages = []string{"English", "Indonesian"}

var (
	ErrDisabled = errors.New("AI analysis is turned off")
	errRunning  = errors.New("this event is already being analyzed")
	errBusy     = errors.New("other events are being analyzed, try again in a moment")
)

// Settings of the analysis
type Settings struct {
	Enabled       bool
	BaseURL       string //Of an API that is compatible with OpenAI, without /chat/completions
	APIKey        string //Empty for servers that need none
	Model         string
	Language      string
	MaskClientIPs bool //Only send the network of a client
}

// DefaultSettings returns the settings of a new installation, the analysis is off
func DefaultSettings() Settings {
	return Settings{BaseURL: DefaultBaseURL, Language: Languages[0], MaskClientIPs: true}
}

// Result is the judgement of the model. Its texts can be wrong, and are influenced by the client
type Result struct {
	Verdict  string //One of verdicts
	Outcome  string //One of outcomes
	Summary  string
	Evidence []string
	Steps    []string

	Model string //That answered
	Time  time.Time
	Count int //Of the event when it was analyzed, to see if more requests followed

	EventFirstSeen time.Time //IDs of events are used again after they were cleared
}

// Options to create a Manager
type Options struct {
	Database *database.Database
	Logger   *logger.Logger
	MaskIP   func(ip string) string //Returns the network of an address
}

// Manager analyzes events and keeps the results. It is safe for concurrent use
type Manager struct {
	options Options
	http    *http.Client
	context context.Context
	cancel  context.CancelFunc

	mutex    sync.Mutex
	settings Settings
	results  map[uint64]Result //By the ID of the event
	running  map[uint64]bool
}

// New creates a Manager with the saved settings and results
func New(options Options) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		options: options,
		http: &http.Client{
			//Neither the event nor the key may go to another address than the one of the settings
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		context:  ctx,
		cancel:   cancel,
		settings: DefaultSettings(),
		results:  map[uint64]Result{},
		running:  map[uint64]bool{},
	}
	options.Database.NewTable(tableName)
	saved := Settings{}
	m.load("settings", &saved)
	if saved.BaseURL != "" {
		//Without it, it is not known which server the key belongs to
		m.settings = saved
	}
	m.load("results", &m.results)
	return m
}

func (m *Manager) load(key string, value any) {
	if !m.options.Database.KeyExists(tableName, key) {
		return
	}
	if err := m.options.Database.Read(tableName, key, value); err != nil {
		m.log("Unable to load the "+key, err)
	}
}

func (m *Manager) save(key string, value any) error {
	err := m.options.Database.Write(tableName, key, value)
	if err != nil {
		m.log("Unable to save the "+key, err)
	}
	return err
}

func (m *Manager) log(message string, err error) {
	if m.options.Logger != nil {
		m.options.Logger.PrintAndLog(logTitle, message, err)
	}
}

// Close cancels the running analyses
func (m *Manager) Close() {
	m.cancel()
}

// Settings returns the current settings. They contain the API key
func (m *Manager) Settings() Settings {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.settings
}

// SetSettings validates, applies and saves the settings. Without an API key the current one is
// kept, unless the base URL changes, as a key must not be sent to another server. A new base
// URL, key or model is tried out first
func (m *Manager) SetSettings(settings Settings) error {
	current := m.Settings()
	var err error
	if settings.BaseURL, err = normalizeBaseURL(settings.BaseURL); err != nil {
		return err
	}
	settings.Model = strings.TrimSpace(settings.Model)
	settings.APIKey = strings.TrimSpace(settings.APIKey)
	if settings.APIKey == "" && settings.BaseURL == current.BaseURL {
		settings.APIKey = current.APIKey
	}
	if len(settings.Model) > maxModelName {
		return errors.New("the name of the model is too long")
	}
	if !slices.Contains(Languages, settings.Language) {
		return errors.New("unknown language")
	}
	if settings.Enabled {
		if settings.Model == "" {
			return errors.New("enter the name of a model")
		}
		if !current.Enabled || settings.BaseURL != current.BaseURL || settings.APIKey != current.APIKey || settings.Model != current.Model {
			ctx, cancel := context.WithTimeout(m.context, checkTimeout)
			defer cancel()
			if err := m.checkAccess(ctx, settings); err != nil {
				return err
			}
		}
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()
	if err := m.save("settings", settings); err != nil {
		return errors.New("the settings could not be saved")
	}
	m.settings = settings
	return nil
}

// RemoveKey deletes the API key and turns the analysis off
func (m *Manager) RemoveKey() error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	settings := m.settings
	settings.Enabled, settings.APIKey = false, ""
	if err := m.save("settings", settings); err != nil {
		return errors.New("the API key could not be removed")
	}
	m.settings = settings
	return nil
}

// Running returns whether the event is being analyzed now
func (m *Manager) Running(event *secevents.Event) bool {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.running[event.ID]
}

// Result returns the last result for the event
func (m *Manager) Result(event *secevents.Event) (result Result, ok bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	result, ok = m.results[event.ID]
	if !ok || !result.EventFirstSeen.Equal(event.FirstSeen) {
		return Result{}, false
	}
	return result, true
}

// Clear removes all results, also those of analyses that are still running
func (m *Manager) Clear() {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.results = map[uint64]Result{}
	m.running = map[uint64]bool{}
	m.save("results", m.results)
}

// Analyze sends the event to the model and keeps the result. It continues if the administrator
// closes the page, as the analysis may be paid for anyway
func (m *Manager) Analyze(event *secevents.Event) (Result, error) {
	settings, err := m.begin(event.ID)
	if err != nil {
		return Result{}, err
	}

	ctx, cancel := context.WithTimeout(m.context, analysisTimeout)
	defer cancel()
	var maskIP func(string) string
	if settings.MaskClientIPs {
		maskIP = m.options.MaskIP
	}
	result, usage, err := m.ask(ctx, settings, describe(event, maskIP))

	m.mutex.Lock()
	defer m.mutex.Unlock()
	wanted := m.running[event.ID]
	delete(m.running, event.ID)
	if err != nil {
		message := fmt.Sprintf("Event %d could not be analyzed", event.ID)
		var unusable *unusableError
		if errors.As(err, &unusable) {
			message += fmt.Sprintf(", %d input and %d output tokens, answer %q", usage.Input, usage.Output, shorten(unusable.answer, maxLoggedAnswer))
		}
		m.log(message, err)
		return Result{}, err
	}
	m.log(fmt.Sprintf("Event %d analyzed by %s, %d input and %d output tokens", event.ID, result.Model, usage.Input, usage.Output), nil)
	result.Time = time.Now()
	result.Count = event.Count
	result.EventFirstSeen = event.FirstSeen
	if wanted {
		m.results[event.ID] = result
		m.dropOldest()
		m.save("results", m.results)
	}
	return result, nil
}

// begin reserves the analysis of an event
func (m *Manager) begin(id uint64) (Settings, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	switch {
	case !m.settings.Enabled:
		return Settings{}, ErrDisabled
	case m.running[id]:
		return Settings{}, errRunning
	case len(m.running) >= maxRunning:
		return Settings{}, errBusy
	}
	m.running[id] = true
	return m.settings, nil
}

// dropOldest limits the number of results, the mutex must be held
func (m *Manager) dropOldest() {
	for len(m.results) > maxResults {
		var oldest uint64
		first := true
		for id, result := range m.results {
			if first || result.Time.Before(m.results[oldest].Time) {
				oldest, first = id, false
			}
		}
		delete(m.results, oldest)
	}
}
