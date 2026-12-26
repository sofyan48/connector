package alert

/*
	delivery.go

	Sends the alerts to the channels
*/

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const maxTelegramText = 3900 //Telegram rejects messages above 4096 characters

// Delivery is the result of the last message to a channel
type Delivery struct {
	Time  time.Time
	Error string //Empty if the message was accepted
}

// deliver sends each channel the alerts it wants, failed messages are tried again
func (m *Manager) deliver(alerts []Alert) {
	if !m.Settings().Enabled {
		return
	}
	var group sync.WaitGroup
	for _, channel := range m.Channels() {
		wanted := []Alert{}
		for _, alert := range alerts {
			if channel.Enabled && slices.Contains(channel.Events, alert.Type) {
				wanted = append(wanted, alert)
			}
		}
		if len(wanted) == 0 {
			continue
		}
		group.Add(1)
		go func() {
			defer group.Done()
			m.sendTo(channel, wanted, m.retryDelays)
		}()
	}
	group.Wait()
}

// Test sends a message to one channel, even if it or the alerts are off
func (m *Manager) Test(channelID string) (Delivery, error) {
	for _, channel := range m.Channels() {
		if channel.ID == channelID {
			return m.sendTo(channel, []Alert{{
				Type:    TypeTest,
				Status:  StatusInfo,
				Title:   "Test alert",
				Message: "Alerts of Connector will be sent here.",
				Time:    m.now(),
			}}, nil), nil
		}
	}
	return Delivery{}, errUnknownChannel
}

func (m *Manager) sendTo(channel Channel, alerts []Alert, retryDelays []time.Duration) Delivery {
	send := func() error {
		if channel.Type == ChannelTelegram {
			return m.sendTelegram(channel.TelegramBotToken, channel.TelegramChatID, alerts)
		}
		return m.sendWebhook(channel.WebhookURL, alerts)
	}
	err := send()
	for _, delay := range retryDelays {
		if err == nil {
			break
		}
		select {
		case <-time.After(delay):
		case <-m.context.Done():
			return Delivery{}
		}
		err = send()
	}
	result := Delivery{Time: m.now()}
	if err != nil {
		result.Error = err.Error()
		m.log("Unable to send an alert to "+channel.Name, err)
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if m.indexOf(channel.ID) >= 0 {
		//Not removed in the meantime
		m.deliveries[channel.ID] = result
	}
	return result
}

// Deliveries returns the last result of each channel by its ID
func (m *Manager) Deliveries() map[string]Delivery {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return maps.Clone(m.deliveries)
}

// text formats alerts for people
func (m *Manager) text(alerts []Alert) string {
	parts := []string{}
	for _, alert := range alerts {
		icon := "ℹ️"
		switch alert.Status {
		case StatusProblem:
			icon = "🔴"
		case StatusResolved:
			icon = "🟢"
		}
		parts = append(parts, icon+" "+alert.Title+"\n"+alert.Message)
	}
	text := strings.Join(parts, "\n\n")
	if m.options.NodeName != "" {
		text = "[" + m.options.NodeName + "]\n" + text
	}
	return text
}

// sendWebhook posts the alerts as JSON. Slack and compatible services show the text field
func (m *Manager) sendWebhook(target string, alerts []Alert) error {
	response, err := m.post(target, struct {
		Node   string  `json:"node"`
		Text   string  `json:"text"`
		Alerts []Alert `json:"alerts"`
	}{m.options.NodeName, m.text(alerts), alerts})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("the server answered with status %d", response.StatusCode)
	}
	return nil
}

func (m *Manager) sendTelegram(token string, chatID string, alerts []Alert) error {
	text := []rune(m.text(alerts))
	if len(text) > maxTelegramText {
		text = append(text[:maxTelegramText], []rune("...")...)
	}
	response, err := m.post(m.telegramAPI+"/bot"+token+"/sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     string(text),
		"disable_web_page_preview": true,
	})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var answer struct {
		Description string `json:"description"`
	}
	json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&answer)
	//lint:ignore ST1005 Telegram is a proper noun
	return fmt.Errorf("Telegram answered with status %d: %s", response.StatusCode, shorten(answer.Description))
}

func (m *Manager) post(target string, payload any) (*http.Response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(m.context, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("invalid URL")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "connector-alert")
	response, err := m.client.Do(request)
	var urlError *url.Error
	if errors.As(err, &urlError) {
		//The URL contains the bot token or the secret of a webhook, keep it out of the log
		return nil, urlError.Err
	}
	return response, err
}
