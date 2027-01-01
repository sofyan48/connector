package alert

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/database/dbinc"
)

const testToken = "123456:abcdefghijklmnopqrstuvwxyz"

var testWebhook = Channel{Name: "Hook", Type: ChannelWebhook, Enabled: true, Events: Events, WebhookURL: "http://127.0.0.1:1/"}

func newTestManager(t *testing.T) (*Manager, *time.Time) {
	t.Helper()
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"), dbinc.BackendLevelDB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	m := New(Options{Database: db, NodeName: "node"})
	t.Cleanup(m.Close)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	settings := DefaultSettings()
	settings.Enabled = true
	if err := m.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if err := m.SetChannel(testWebhook); err != nil {
		t.Fatal(err)
	}
	return m, &now
}

// expect checks the titles of all queued alerts
func expect(t *testing.T, m *Manager, titles ...string) []Alert {
	t.Helper()
	alerts := []Alert{}
	for len(m.queue) > 0 {
		alerts = append(alerts, <-m.queue)
	}
	if len(alerts) != len(titles) {
		t.Fatalf("got %d alerts %v, want %v", len(alerts), alerts, titles)
	}
	for i, title := range titles {
		if !strings.Contains(alerts[i].Title, title) {
			t.Fatalf("alert %d is %q, want %q", i, alerts[i].Title, title)
		}
	}
	return alerts
}

func TestUpstream(t *testing.T) {
	m, now := newTestManager(t)
	check := func(status int) {
		*now = now.Add(30 * time.Second)
		m.ObserveUpstream("a.com", "http://10.0.0.1", status)
	}
	check(0)
	check(0)
	check(200) //A short problem is not reported
	check(502)
	m.ObserveUpstream("a.com", "http://10.0.0.1", 502) //At the same time, counted once
	check(502)
	expect(t, m)
	check(502)
	expect(t, m, "Upstream is down")
	check(0)
	expect(t, m)
	check(404) //It answers
	expect(t, m, "back online")

	//Down again within the pause, reported once that is over
	for range 5 {
		check(0)
	}
	expect(t, m)
	*now = now.Add(time.Hour)
	check(0)
	expect(t, m, "Upstream is down")

	//No late message after the alerts were off
	channel := m.Channels()[0]
	channel.Events = []Type{TypeLogin}
	m.SetChannel(channel)
	check(200)
	channel.Events = Events
	m.SetChannel(channel)
	check(200)
	expect(t, m)
}

func TestCertificates(t *testing.T) {
	m, now := newTestManager(t)
	day := 24 * time.Hour
	start := *now
	certificate := Certificate{"a.com", start.Add(-70 * day), start.Add(20 * day)}
	shortLived := Certificate{"short", start, start.Add(6 * day)}
	check := func(after time.Duration, titles ...string) {
		t.Helper()
		*now = start.Add(after)
		m.checkCertificates([]Certificate{certificate})
		expect(t, m, titles...)
	}
	m.checkCertificates([]Certificate{shortLived})
	expect(t, m)
	check(0)
	check(7*day, "expires soon")
	check(8 * day)
	check(14*day, "expires soon")

	//Not repeated after a restart
	restarted := New(m.options)
	restarted.now = m.now
	restarted.checkCertificates([]Certificate{certificate})
	expect(t, restarted)

	check(17*day, "expires soon")
	check(19*day, "expires soon")
	check(21*day, "has expired")
	check(22 * day)

	//Renewed
	certificate.NotAfter = start.Add(100 * day)
	check(23 * day)
	check(90*day, "expires soon")
}

func TestRenewalFailed(t *testing.T) {
	m, now := newTestManager(t)
	m.RenewalFailed("a.com", []string{"a.com"}, errors.New("no DNS"))
	m.RenewalFailed("a.com", []string{"a.com"}, errors.New("no DNS"))
	alerts := expect(t, m, "renewal failed")
	if !strings.Contains(alerts[0].Message, "no DNS") {
		t.Fatal(alerts[0].Message)
	}
	*now = now.Add(24 * time.Hour)
	m.RenewalFailed("a.com", []string{"a.com"}, nil)
	expect(t, m, "renewal failed")
}

func TestScannerBans(t *testing.T) {
	m, now := newTestManager(t)
	m.ScannerBanned("192.0.2.1", "Trap paths", "a.com")
	expect(t, m, "Scanner banned")
	for i := range 8 {
		m.ScannerBanned(fmt.Sprintf("192.0.2.%d", i+2), "Trap paths", "a.com")
	}
	m.tick()
	expect(t, m)
	*now = now.Add(31 * time.Minute)
	m.tick()
	alerts := expect(t, m, "8 scanners banned")
	if !strings.Contains(alerts[0].Message, "and 3 more") {
		t.Fatal(alerts[0].Message)
	}
	*now = now.Add(31 * time.Minute)
	m.tick()
	expect(t, m)
}

func TestThreats(t *testing.T) {
	m, now := newTestManager(t)
	m.ThreatDetected("192.0.2.1", "SQL injection", "a.com", false)
	alerts := expect(t, m, "Threat detected")
	if !strings.HasPrefix(alerts[0].Message, "SQL injection from 192.0.2.1 on a.com\n") {
		t.Fatal(alerts[0].Message)
	}
	//Bans have their own pause
	m.ScannerBanned("192.0.2.1", "Trap paths", "a.com")
	expect(t, m, "Scanner banned")

	for range 50 {
		m.ThreatDetected("192.0.2.1", "Private key", "a.com", true)
	}
	expect(t, m)
	*now = now.Add(31 * time.Minute)
	m.tick()
	alerts = expect(t, m, "50 threats detected")
	if strings.Count(alerts[0].Message, "Private key in a response of a.com to 192.0.2.1") != 1 {
		t.Fatal(alerts[0].Message)
	}
}

func TestFailedLogins(t *testing.T) {
	m, now := newTestManager(t)
	for range 4 {
		m.LoginFailed("192.0.2.1")
	}
	*now = now.Add(11 * time.Minute) //Out of the time window
	for i := range 4 {
		m.LoginFailed(fmt.Sprintf("192.0.2.%d", i))
	}
	expect(t, m)
	m.LoginFailed("192.0.2.9")
	alerts := expect(t, m, "Failed logins")
	if !strings.Contains(alerts[0].Message, "5 failed logins") || !strings.Contains(alerts[0].Message, "192.0.2.9") {
		t.Fatal(alerts[0].Message)
	}
	m.LoginFailed("192.0.2.9")
	expect(t, m)
}

func TestLoginFromNewAddress(t *testing.T) {
	m, _ := newTestManager(t)
	m.TrustAddress("192.0.2.1")
	m.LoginSucceeded("admin", "192.0.2.1")
	expect(t, m)
	m.LoginSucceeded("admin", "2001:db8::1")
	expect(t, m, "new address")
	m.LoginSucceeded("admin", "2001:db8::2") //Same network
	expect(t, m)

	restarted := New(m.options)
	restarted.now = m.now
	restarted.LoginSucceeded("admin", "2001:db8::1")
	expect(t, restarted)
	for i := range 2 * maxKnownSources {
		restarted.LoginSucceeded("admin", fmt.Sprintf("10.0.%d.1", i))
	}
	if len(restarted.logins.known) != maxKnownSources {
		t.Fatalf("%d addresses are kept", len(restarted.logins.known))
	}
}

func TestDisabled(t *testing.T) {
	m, _ := newTestManager(t)
	settings := m.Settings()
	settings.Enabled = false
	if err := m.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	m.RenewalFailed("a.com", nil, nil)
	m.ScannerBanned("192.0.2.1", "", "")
	m.LoginSucceeded("admin", "192.0.2.1")
	expect(t, m)

	var none *Manager
	none.ObserveUpstream("", "", 0)
	none.RenewalFailed("", nil, nil)
	none.ScannerBanned("", "", "")
	none.ThreatDetected("", "", "", false)
	none.LoginFailed("")
	none.LoginSucceeded("", "")
}

func TestSettings(t *testing.T) {
	m, _ := newTestManager(t)
	settings := m.Settings()
	settings.CooldownMinutes = 0
	if m.SetSettings(settings) == nil {
		t.Fatal("invalid limit accepted")
	}
	settings.CooldownMinutes = 7
	if err := m.SetSettings(settings); err != nil {
		t.Fatal(err)
	}
	if New(m.options).Settings() != settings {
		t.Fatal("the settings were not saved")
	}
}

func TestChannels(t *testing.T) {
	m, _ := newTestManager(t)
	telegram := Channel{Name: "Chat", Type: ChannelTelegram, Enabled: true, Events: Events, TelegramBotToken: testToken, TelegramChatID: "-100"}
	for name, change := range map[string]func(*Channel){
		"name":     func(c *Channel) { c.Name = " " },
		"type":     func(c *Channel) { c.Type = "mail" },
		"events":   func(c *Channel) { c.Events = nil },
		"event":    func(c *Channel) { c.Events = []Type{TypeTest} },
		"scheme":   func(c *Channel) { c.Type = ChannelWebhook; c.WebhookURL = "file:///etc/passwd" },
		"no token": func(c *Channel) { c.TelegramBotToken = "" },
		"token":    func(c *Channel) { c.TelegramBotToken = "../x" },
		"chat":     func(c *Channel) { c.TelegramChatID = "a b" },
		"ID":       func(c *Channel) { c.ID = "unknown" },
	} {
		channel := telegram
		change(&channel)
		if m.SetChannel(channel) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := m.SetChannel(telegram); err != nil {
		t.Fatal(err)
	}

	//The token is kept without a new one, also after a restart
	saved := m.Channels()[1]
	saved.TelegramBotToken = ""
	saved.Name = "Renamed"
	if err := m.SetChannel(saved); err != nil {
		t.Fatal(err)
	}
	channels := New(m.options).Channels()
	if len(channels) != 2 || channels[1].Name != "Renamed" || channels[1].TelegramBotToken != testToken {
		t.Fatal(channels)
	}

	//It is removed when the channel becomes a webhook
	saved.Type, saved.WebhookURL = ChannelWebhook, "https://example.com"
	if err := m.SetChannel(saved); err != nil {
		t.Fatal(err)
	}
	if m.Channels()[1].TelegramBotToken != "" {
		t.Fatal("the token was not removed")
	}
	if err := m.RemoveChannel(saved.ID); err != nil || len(m.Channels()) != 1 || m.RemoveChannel(saved.ID) == nil {
		t.Fatal("not removed once", err)
	}
	for len(m.Channels()) < maxChannels {
		if err := m.SetChannel(testWebhook); err != nil {
			t.Fatal(err)
		}
	}
	if m.SetChannel(testWebhook) == nil {
		t.Fatal("too many channels accepted")
	}
}

func TestDelivery(t *testing.T) {
	m, _ := newTestManager(t)
	var attempts atomic.Int32
	var mutex sync.Mutex
	texts := map[string]string{} //By path
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/all" && attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		body := map[string]any{}
		json.NewDecoder(r.Body).Decode(&body)
		if strings.HasPrefix(r.URL.Path, "/bot") && (r.URL.Path != "/bot"+testToken+"/sendMessage" || body["chat_id"] != "42") {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, `{"description":"chat not found"}`)
			return
		}
		mutex.Lock()
		defer mutex.Unlock()
		texts[r.URL.Path] += body["text"].(string)
	}))
	defer server.Close()
	m.telegramAPI = server.URL
	m.retryDelays = []time.Duration{time.Millisecond}
	m.RemoveChannel(m.Channels()[0].ID)
	for _, channel := range []Channel{
		{Name: "all", Type: ChannelWebhook, Enabled: true, Events: Events, WebhookURL: server.URL + "/all"},
		{Name: "chat", Type: ChannelTelegram, Enabled: true, Events: []Type{TypeCertificate}, TelegramBotToken: testToken, TelegramChatID: "42"},
		{Name: "login", Type: ChannelWebhook, Enabled: true, Events: []Type{TypeLogin}, WebhookURL: server.URL + "/login"},
		{Name: "off", Type: ChannelWebhook, Events: Events, WebhookURL: server.URL + "/off"},
		{Name: "wrong", Type: ChannelTelegram, Enabled: true, Events: Events, TelegramBotToken: testToken, TelegramChatID: "43"},
	} {
		if err := m.SetChannel(channel); err != nil {
			t.Fatal(err)
		}
	}
	m.deliver([]Alert{
		{Type: TypeUpstream, Title: "One"},
		{Type: TypeCertificate, Title: "Two", Message: strings.Repeat("ü", 5000)},
	})
	if attempts.Load() != 2 {
		t.Errorf("%d attempts", attempts.Load())
	}
	all, chat := texts["/all"], texts["/bot"+testToken+"/sendMessage"]
	if !strings.Contains(all, "One") || !strings.Contains(all, "Two") || !strings.Contains(all, "[node]") {
		t.Error("wrong webhook text")
	}
	if strings.Contains(chat, "One") || !strings.Contains(chat, "Two") || len([]rune(chat)) > 4096 {
		t.Error("wrong Telegram text")
	}
	if len(texts) != 2 {
		t.Error("sent to a channel that does not want it")
	}
	channels, deliveries := m.Channels(), m.Deliveries()
	if len(deliveries) != 3 || deliveries[channels[0].ID].Error != "" || deliveries[channels[1].ID].Error != "" ||
		!strings.Contains(deliveries[channels[4].ID].Error, "chat not found") {
		t.Error(deliveries)
	}

	//A test works for a channel that is off
	if result, err := m.Test(channels[3].ID); err != nil || result.Error != "" || !strings.Contains(texts["/off"], "Test") {
		t.Error(result, err)
	}
	if _, err := m.Test("unknown"); err == nil {
		t.Error("tested an unknown channel")
	}

	//Errors must not reveal the token or the URL
	server.Close()
	for _, channel := range channels[:2] {
		result, _ := m.Test(channel.ID)
		if result.Error == "" || strings.Contains(result.Error, testToken) || strings.Contains(result.Error, "/all") {
			t.Error(result.Error)
		}
	}
}
