package sender

import (
	"context"
	"fmt"
	"net/smtp"
	"strings"

	"github.com/sirupsen/logrus"
)

// SMTPConfig configures outbound email delivery.
type SMTPConfig struct {
	Enabled  bool
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// EmailSender dispatches email notifications via SMTP or logs simulated delivery when SMTP is disabled.
type EmailSender struct {
	cfg SMTPConfig
	log *logrus.Logger
}

// NewEmailSender constructs an EmailSender.
func NewEmailSender(cfg SMTPConfig, log *logrus.Logger) *EmailSender {
	if cfg.From == "" {
		cfg.From = "noreply@mini-ecommerce.local"
	}
	return &EmailSender{cfg: cfg, log: log}
}

// Send delivers an email message to the recipient address.
func (s *EmailSender) Send(_ context.Context, to, subject, body string) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("recipient email is empty")
	}

	if !s.cfg.Enabled {
		s.log.WithFields(logrus.Fields{
			"to":      to,
			"subject": subject,
		}).Info("simulated email notification dispatched")
		return nil
	}

	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	var auth smtp.Auth
	if s.cfg.Username != "" {
		auth = smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	}

	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"utf-8\"\r\n\r\n%s\r\n",
		s.cfg.From, to, subject, body,
	)

	if err := smtp.SendMail(addr, auth, s.cfg.From, []string{to}, []byte(msg)); err != nil {
		return fmt.Errorf("send smtp email: %w", err)
	}
	return nil
}
