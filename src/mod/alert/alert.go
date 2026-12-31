package alert

/*
	alert.go

	Notifies the administrator about problems that need a reaction: an upstream that
	is down, a certificate that is about to expire or cannot be renewed, scanners that
	were banned, detected attacks and data leaks, and suspicious logins to the management interface.

	The functions that report what happened are in triggers.go. They never block, the
	alerts are delivered in the background, see delivery.go.
*/

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/info/logger"
)

const (
	tableName = "alert"
	logTitle  = "alert"

	queueSize    = 200             //Alerts are dropped above this, e.g. while all channels are unreachable
	maxBatch     = 20              //Upper limit of alerts in one message
	batchDelay   = 5 * time.Second //Alerts within this time are sent as one message
	tickInterval = time.Minute
)

type Type string

const (
	TypeUpstream    Type = "upstream"
	TypeCertificate Type = "certificate"
	TypeScanner     Type = "scanner"
	TypeThreat      Type = "threat"
	TypeLogin       Type = "login"
	TypeTest        Type = "test"
)

type Status string

const (
	StatusProblem  Status = "problem"
	StatusResolved Status = "resolved"
	StatusInfo     Status = "info"
)

// Alert is one notification
type Alert struct {
	Type    Type      `json:"type"`
	Status  Status    `json:"status"`
	Title   string    `json:"title"`
	Message string    `json:"message"`
	Time    time.Time `json:"time"`
}

// Settings of the alerts, shared by all channels
type Settings struct {
	Enabled            bool
	UpstreamFailures   int //Failed checks in a row before an upstream is reported
	LoginFailures      int //Failed logins within LoginWindowMinutes before they are reported
	LoginWindowMinutes int
	CooldownMinutes    int //Pause before the same alert is sent again
}

// DefaultSettings returns the settings of a new installation, the alerts are off
func DefaultSettings() Settings {
	return Settings{
		UpstreamFailures:   3,
		LoginFailures:      5,
		LoginWindowMinutes: 10,
		CooldownMinutes:    30,
	}
}

func (s *Settings) cooldown() time.Duration {
	return time.Duration(s.CooldownMinutes) * time.Minute
}

func (s *Settings) validate() error {
	for _, limit := range []struct {
		name            string
		value, min, max int
	}{
		{"failed checks", s.UpstreamFailures, 1, 20},
		{"failed logins", s.LoginFailures, 1, 100},
		{"login time window", s.LoginWindowMinutes, 1, 1440},
		{"pause between alerts", s.CooldownMinutes, 1, 1440},
	} {
		if limit.value < limit.min || limit.value > limit.max {
			return fmt.Errorf("%s must be between %d and %d", limit.name, limit.min, limit.max)
		}
	}
	return nil
}

// Options to create a Manager
type Options struct {
	Database     *database.Database
	Logger       *logger.Logger
	NodeName     string               //Shown in the alerts to tell several nodes apart
	Certificates func() []Certificate //Returns the certificates to check, optional
}

// Manager decides which alerts are sent. It is safe for concurrent use, a nil Manager ignores everything
type Manager struct {
	options     Options
	now         func() time.Time
	client      *http.Client
	telegramAPI string
	retryDelays []time.Duration
	queue       chan Alert
	context     context.Context
	cancel      context.CancelFunc

	mutex        sync.Mutex
	settings     Settings
	channels     []Channel
	upstreams    map[string]*upstreamState
	renewals     map[string]time.Time //Last alert about a failed renewal
	certificates map[string]certificateState
	nextScan     time.Time //Of the certificates
	bans         summary
	threats      summary
	logins       loginState
	deliveries   map[string]Delivery //Last one of each channel, by its ID
}

// New creates a Manager with the saved settings
func New(options Options) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		options: options,
		now:     time.Now,
		client: &http.Client{
			Timeout: 10 * time.Second,
			//A redirect would turn the POST request into a GET request
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		telegramAPI:  "https://api.telegram.org",
		retryDelays:  []time.Duration{5 * time.Second, 30 * time.Second},
		queue:        make(chan Alert, queueSize),
		context:      ctx,
		cancel:       cancel,
		settings:     DefaultSettings(),
		upstreams:    map[string]*upstreamState{},
		renewals:     map[string]time.Time{},
		certificates: map[string]certificateState{},
		logins:       loginState{known: map[string]time.Time{}},
		deliveries:   map[string]Delivery{},
	}
	options.Database.NewTable(tableName)
	m.load("settings", &m.settings)
	m.load("channels", &m.channels)
	m.load("certificates", &m.certificates)
	m.load("logins", &m.logins.known)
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

// Start delivers alerts in the background until Close is called
func (m *Manager) Start() {
	go func() {
		ticker := time.NewTicker(tickInterval)
		defer ticker.Stop()
		for {
			select {
			case <-m.context.Done():
				return
			case <-ticker.C:
				m.tick()
			case first := <-m.queue:
				m.deliver(m.collect(first))
			}
		}
	}()
}

// Close stops the delivery. Alerts that were not sent yet are lost
func (m *Manager) Close() {
	m.cancel()
}

// collect waits a moment for more alerts, as one problem often affects many hosts
func (m *Manager) collect(first Alert) []Alert {
	batch := []Alert{first}
	timer := time.NewTimer(batchDelay)
	defer timer.Stop()
	for len(batch) < maxBatch {
		select {
		case next := <-m.queue:
			batch = append(batch, next)
		case <-timer.C:
			return batch
		case <-m.context.Done():
			return batch
		}
	}
	return batch
}

// send queues an alert
func (m *Manager) send(alert Alert) {
	alert.Time = m.now()
	select {
	case m.queue <- alert:
	default:
		m.log("Too many alerts are waiting, dropped: "+alert.Title, nil)
	}
}

// Settings returns the current settings
func (m *Manager) Settings() Settings {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.settings
}

// SetSettings validates, applies and saves the settings
func (m *Manager) SetSettings(settings Settings) error {
	if err := settings.validate(); err != nil {
		return err
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if err := m.save("settings", settings); err != nil {
		return errors.New("the settings could not be saved")
	}
	m.settings = settings
	m.nextScan = time.Time{} //Report certificates soon after the alerts were enabled
	return nil
}

// wants returns true if a channel receives this type of alert, the mutex must be held
func (m *Manager) wants(alertType Type) bool {
	return m.settings.Enabled && slices.ContainsFunc(m.channels, func(channel Channel) bool {
		return channel.Enabled && slices.Contains(channel.Events, alertType)
	})
}
