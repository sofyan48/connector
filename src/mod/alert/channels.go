package alert

/*
	channels.go

	The places where alerts are sent to. Each channel selects the types of alerts it receives
*/

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	maxChannels    = 20
	maxChannelName = 64
)

type ChannelType string

const (
	ChannelWebhook  ChannelType = "webhook"
	ChannelTelegram ChannelType = "telegram"
)

// Events are the types of alerts that a channel can receive
var Events = []Type{TypeUpstream, TypeCertificate, TypeScanner, TypeThreat, TypeLogin}

// Channel is a webhook or a Telegram chat
type Channel struct {
	ID               string
	Name             string
	Type             ChannelType
	Enabled          bool
	Events           []Type
	WebhookURL       string
	TelegramBotToken string
	TelegramChatID   string
}

var (
	errUnknownChannel = errors.New("this channel does not exist")

	validBotToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]{20,}$`)
	validChatID   = regexp.MustCompile(`^(-?[0-9]+|@[A-Za-z0-9_]+)$`)
)

// normalize validates the channel and removes the fields of other types
func (c *Channel) normalize() error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" || len([]rune(c.Name)) > maxChannelName {
		return fmt.Errorf("enter a name of at most %d characters", maxChannelName)
	}
	for _, event := range c.Events {
		if !slices.Contains(Events, event) {
			return errors.New("unknown type of alert")
		}
	}
	if len(c.Events) == 0 {
		return errors.New("select at least one type of alert")
	}

	switch c.Type {
	case ChannelWebhook:
		c.TelegramBotToken, c.TelegramChatID = "", ""
		c.WebhookURL = strings.TrimSpace(c.WebhookURL)
		target, err := url.Parse(c.WebhookURL)
		if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" {
			return errors.New("the webhook must be a http:// or https:// URL")
		}
	case ChannelTelegram:
		c.WebhookURL = ""
		c.TelegramBotToken = strings.TrimSpace(c.TelegramBotToken)
		c.TelegramChatID = strings.TrimSpace(c.TelegramChatID)
		if !validChatID.MatchString(c.TelegramChatID) {
			return errors.New("the Telegram chat ID must be a number or a @channel name")
		}
		if !validBotToken.MatchString(c.TelegramBotToken) {
			return errors.New("the Telegram bot token is missing or invalid")
		}
	default:
		return errors.New("unknown type of channel")
	}
	return nil
}

// Channels returns a copy of all channels. They contain the bot tokens
func (m *Manager) Channels() []Channel {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return append([]Channel{}, m.channels...)
}

// indexOf returns -1 if the channel does not exist, the mutex must be held
func (m *Manager) indexOf(id string) int {
	return slices.IndexFunc(m.channels, func(channel Channel) bool { return channel.ID == id })
}

// SetChannel adds a channel if it has no ID, otherwise it replaces the one with the same ID.
// Without a bot token the current one is kept
func (m *Manager) SetChannel(channel Channel) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	index := -1
	if channel.ID != "" {
		index = m.indexOf(channel.ID)
		if index < 0 {
			return errUnknownChannel
		}
		if strings.TrimSpace(channel.TelegramBotToken) == "" {
			channel.TelegramBotToken = m.channels[index].TelegramBotToken
		}
	} else if len(m.channels) >= maxChannels {
		return fmt.Errorf("at most %d channels are allowed", maxChannels)
	}
	if err := channel.normalize(); err != nil {
		return err
	}

	channels := slices.Clone(m.channels)
	if index < 0 {
		channel.ID = rand.Text()
		channels = append(channels, channel)
	} else {
		channels[index] = channel
	}
	return m.setChannels(channels)
}

// RemoveChannel removes a channel with its bot token
func (m *Manager) RemoveChannel(id string) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	index := m.indexOf(id)
	if index < 0 {
		return errUnknownChannel
	}
	if err := m.setChannels(slices.Delete(slices.Clone(m.channels), index, index+1)); err != nil {
		return err
	}
	delete(m.deliveries, id)
	return nil
}

// setChannels saves and applies the channels, the mutex must be held
func (m *Manager) setChannels(channels []Channel) error {
	if err := m.save("channels", channels); err != nil {
		return errors.New("the channels could not be saved")
	}
	m.channels = channels
	m.nextScan = time.Time{} //A channel may be the first one for certificates
	return nil
}
