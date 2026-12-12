package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"github.com/monarch-security/monarch/apps/gateway/internal/config"
	"github.com/monarch-security/monarch/apps/gateway/internal/database"
	"github.com/monarch-security/monarch/apps/gateway/internal/model"
)

type Service struct {
	store  *database.Store
	cfg    config.Config
	logger *slog.Logger
	client *http.Client
}

func NewService(store *database.Store, cfg config.Config, logger *slog.Logger) *Service {
	return &Service{
		store:  store,
		cfg:    cfg,
		logger: logger,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *Service) PublishAsync(workspaceID, event string, payload any) {
	go func() {
		ctx, cancel := context.WithTimeout(database.WithWorkspace(context.Background(), workspaceID), 20*time.Second)
		defer cancel()
		if err := s.Publish(ctx, workspaceID, event, payload); err != nil {
			s.logger.Warn("notification dispatch failed", "event", event, "error", err)
		}
	}()
}

func (s *Service) Publish(ctx context.Context, workspaceID, event string, payload any) error {
	if !s.store.BoolSetting(ctx, workspaceID, "notifications.enabled", true) {
		return nil
	}
	channels, err := s.store.NotificationChannelsForEvent(ctx, workspaceID, event)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	for _, channel := range channels {
		if err := s.deliver(ctx, channel, event, raw); err != nil {
			s.logger.Warn("notification delivery failed", "channel", channel.Name, "event", event, "error", err)
		}
	}
	return nil
}

func (s *Service) DeliverTest(ctx context.Context, workspaceID, channelID string) error {
	channels, err := s.store.ListNotificationChannels(ctx, workspaceID)
	if err != nil {
		return err
	}
	for _, channel := range channels {
		if channel.ID == channelID {
			return s.deliver(ctx, channel, "notification.test", json.RawMessage(`{"message":"Monarch notification test"}`))
		}
	}
	return model.ErrNotFound
}

func (s *Service) deliver(ctx context.Context, channel model.NotificationChannel, event string, payload json.RawMessage) error {
	deliveryID, err := s.store.CreateNotificationDelivery(ctx, channel.ID, event, payload)
	if err != nil {
		return err
	}
	lastError := ""
	if err := s.send(ctx, channel, event, payload); err != nil {
		lastError = err.Error()
		s.store.FinishNotificationDelivery(ctx, deliveryID, "failed", lastError)
		return err
	}
	s.store.FinishNotificationDelivery(ctx, deliveryID, "delivered", "")
	return nil
}

func (s *Service) send(ctx context.Context, channel model.NotificationChannel, event string, payload json.RawMessage) error {
	switch channel.Kind {
	case "webhook":
		return s.sendWebhook(ctx, channel, event, payload)
	case "slack":
		return s.sendSlack(ctx, channel, event, payload)
	case "email":
		return s.sendEmail(ctx, channel, event, payload)
	default:
		return fmt.Errorf("unsupported channel kind %q", channel.Kind)
	}
}

type webhookConfig struct {
	URL    string `json:"url"`
	Secret string `json:"secret"`
}

func (s *Service) sendWebhook(ctx context.Context, channel model.NotificationChannel, event string, payload json.RawMessage) error {
	var cfg webhookConfig
	if err := json.Unmarshal(channel.Config, &cfg); err != nil {
		return fmt.Errorf("invalid webhook config: %w", err)
	}
	if err := s.validateDestination(cfg.URL); err != nil {
		return err
	}
	envelope, _ := json.Marshal(map[string]any{
		"event":     event,
		"timestamp": time.Now().UTC(),
		"data":      payload,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(envelope))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Monarch-Notifications/0.1")
	req.Header.Set("X-Monarch-Event", event)
	if cfg.Secret != "" {
		mac := hmac.New(sha256.New, []byte(cfg.Secret))
		_, _ = mac.Write(envelope)
		req.Header.Set("X-Monarch-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %d", resp.StatusCode)
	}
	return nil
}

func (s *Service) sendSlack(ctx context.Context, channel model.NotificationChannel, event string, payload json.RawMessage) error {
	var cfg struct {
		WebhookURL string `json:"webhook_url"`
	}
	if err := json.Unmarshal(channel.Config, &cfg); err != nil {
		return fmt.Errorf("invalid Slack config: %w", err)
	}
	if err := s.validateDestination(cfg.WebhookURL); err != nil {
		return err
	}
	text := fmt.Sprintf("Monarch event `%s`: %s", event, truncate(string(payload), 1500))
	body, _ := json.Marshal(map[string]string{"text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("slack webhook returned %d", resp.StatusCode)
	}
	return nil
}

type emailConfig struct {
	To []string `json:"to"`
}

func (s *Service) sendEmail(_ context.Context, channel model.NotificationChannel, event string, payload json.RawMessage) error {
	if s.cfg.SMTP.Host == "" || s.cfg.SMTP.From == "" {
		return fmt.Errorf("SMTP is not configured")
	}
	var cfg emailConfig
	if err := json.Unmarshal(channel.Config, &cfg); err != nil || len(cfg.To) == 0 {
		return fmt.Errorf("invalid email config")
	}
	subject := "Monarch notification: " + event
	body := fmt.Sprintf("Event: %s\r\nTime: %s\r\n\r\n%s\r\n", event, time.Now().UTC().Format(time.RFC3339), truncate(string(payload), 10000))
	message := []byte("From: " + s.cfg.SMTP.From + "\r\n" +
		"To: " + strings.Join(cfg.To, ",") + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" + body)
	addr := fmt.Sprintf("%s:%d", s.cfg.SMTP.Host, s.cfg.SMTP.Port)
	var auth smtp.Auth
	if s.cfg.SMTP.Username != "" {
		auth = smtp.PlainAuth("", s.cfg.SMTP.Username, s.cfg.SMTP.Password, s.cfg.SMTP.Host)
	}
	return smtp.SendMail(addr, auth, s.cfg.SMTP.From, cfg.To, message)
}

func (s *Service) validateDestination(raw string) error {
	if raw == "" {
		return fmt.Errorf("destination URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return fmt.Errorf("invalid destination URL")
	}
	if parsed.Scheme != "https" {
		allowedDevHTTP := s.cfg.IsDevelopment() && parsed.Scheme == "http"
		if !allowedDevHTTP {
			return fmt.Errorf("destination URL must use https")
		}
	}
	return nil
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "…"
}
