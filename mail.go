// Library for configuring mail client and sending mail using HTTP templates.
package httpmail

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/Maldiran/httpconfig"
	"github.com/Maldiran/httpview"
	"github.com/wneessen/go-mail"
)

// Holds name displayed in email client and an email address
type MailIdentity struct {
	Name string
	Mail string
}

// Holds From and ReplyTo MailIdentity structs for the sender.
type MailSender struct {
	From    MailIdentity
	ReplyTo MailIdentity
}

// A configuration struct for the mail server, populated from environment variables.
type CfgMail struct {
	smtpUser     string
	smtpPassword string
	smtpPort     uint16
	smtpDomain   string
	smtpAuthType mail.SMTPAuthType
	smtpTls      mail.TLSPolicy
}

var config CfgMail

// This function configures mail server by reading values from the following environment variables:
// - SMTP_USER - smtp username;
// - SMTP_PASSWORD - smtp password;
// - SMTP_PORT - smtp server port;
// - SMTP_DOMAIN - smtp server domain;
// - SMTP_AUTH_TYPE - authentication type, must be string value of SMTPAuthType from github.com/wneessen/go-mail. Default is SMTPAuthAutoDiscover.
// - SMTP_TLS - smtp tls settings, must be string value of TLSPolicy from github.com/wneessen/go-mail. Default is TLSMandatory.
func Config() error {
	if err := config.config(); err != nil {
		return err
	}
	return nil
}

// Function for sending mail.
// Uses values from CfgMail struct to connect to the mail server.
// User must provide sender information, recipient email, message subject, httpview.View (containing Text and HTML templates), and data to populate those templates
func SendMail(sender MailSender, destination, subject string, view *httpview.View, data any) error {
	message := mail.NewMsg()
	if err := message.FromFormat(sender.From.Name, sender.From.Mail); err != nil {
		slog.Warn("failed to set FROM address",
			slog.Any("err", err),
		)
		return err
	}
	if err := message.ReplyToFormat(sender.ReplyTo.Name, sender.ReplyTo.Mail); err != nil {
		slog.Warn("failed to set FROM address",
			slog.Any("err", err),
		)
		return err
	}
	if err := message.To(destination); err != nil {
		slog.Warn("failed to set TO address",
			slog.Any("err", err),
		)
		return err
	}
	message.Subject(subject)

	// We cannot use SetBodyHTMLTemplate or AddAlternativeTextTemplate here, because they do not support named templates (fixed on github, awaiting release)
	htBuf := bytes.NewBuffer(nil)
	if err := view.RenderHtml(htBuf, data); err != nil {
		slog.Warn("failed to parse html template",
			slog.Any("err", err),
		)
		return err
	}
	ttBuf := bytes.NewBuffer(nil)
	if err := view.RenderText(ttBuf, data); err != nil {
		slog.Warn("failed to parse text template",
			slog.Any("err", err),
		)
		return err
	}
	message.SetBodyString(mail.TypeTextHTML, htBuf.String())
	message.AddAlternativeString(mail.TypeTextPlain, ttBuf.String())

	client, err := mail.NewClient(
		config.smtpDomain,
		mail.WithSMTPAuth(config.smtpAuthType),
		mail.WithPort(int(config.smtpPort)),
		mail.WithUsername(config.smtpUser),
		mail.WithPassword(config.smtpPassword),
		mail.WithTLSPolicy(config.smtpTls),
	)
	if err != nil {
		slog.Warn("failed to create new mail delivery client",
			slog.Any("err", err),
		)
		return err
	}
	if err := client.DialAndSend(message); err != nil {
		slog.Warn("failed to deliver mail",
			slog.Any("err", err),
		)
		return err
	}
	return nil
}

func (cfg *CfgMail) config() error {
	var err error

	cfg.smtpUser, err = httpconfig.EnvGet("SMTP_USER", "", func(s string) (string, error) { return s, nil })
	if err != nil {
		return fmt.Errorf("cfgMail.config: %w", err)
	}

	cfg.smtpPassword, err = httpconfig.EnvGet("SMTP_PASSWORD", "", func(s string) (string, error) { return s, nil })
	if err != nil {
		return fmt.Errorf("cfgMail.config: %w", err)
	}

	cfg.smtpPort, err = httpconfig.EnvGet("SMTP_PORT", 587, func(s string) (uint16, error) {
		a, err := strconv.ParseUint(s, 10, 16)
		return uint16(a), err
	})
	if err != nil {
		return fmt.Errorf("cfgMail.config: %w", err)
	}

	cfg.smtpDomain, err = httpconfig.EnvGet("SMTP_DOMAIN", "", func(s string) (string, error) { return s, nil })
	if err != nil {
		return fmt.Errorf("cfgMail.config: %w", err)
	}

	cfg.smtpAuthType, err = httpconfig.EnvGet("SMTP_AUTH_TYPE", mail.SMTPAuthAutoDiscover, func(s string) (mail.SMTPAuthType, error) {
		var l mail.SMTPAuthType
		if err := l.UnmarshalString(s); err != nil {
			return l, err
		}
		return l, nil
	})
	if err != nil {
		return fmt.Errorf("logConfig: %w", err)
	}

	cfg.smtpTls, err = httpconfig.EnvGet("SMTP_TLS", mail.TLSMandatory, func(s string) (mail.TLSPolicy, error) {
		switch s {
		case "TLSMandatory":
			return mail.TLSMandatory, nil
		case "TLSOpportunistic":
			return mail.TLSOpportunistic, nil
		case "NoTLS":
			return mail.NoTLS, nil
		default:
			return mail.TLSMandatory, errors.New("Unknown option for SMTP_TLS")
		}
	})
	if err != nil {
		return fmt.Errorf("cfgMail.config: %w", err)
	}

	return nil
}
