package authserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultResendEndpoint = "https://api.resend.com/emails"
	DefaultFromEmail      = "VPro Accounts <noreply@boostao.ca>"
	DefaultSMTPPort       = 587
)

// Mailer delivers account transactional emails such as password reset codes.
type Mailer interface {
	SendPasswordReset(ctx context.Context, toEmail, displayName, code string, expiresIn time.Duration) error
}

// MailerConfig configures the pluggable Mailer selection.
type MailerConfig struct {
	Env               string // "dev" | "prod"
	Mode              string // "", "auto", "resend", "smtp", "log"
	AllowLogInProd    bool   // explicit opt-in required to allow LogMailer in prod
	FromEmail         string
	ResendAPIKey      string
	ResendEndpoint    string
	SMTPHost          string
	SMTPPort          int
	SMTPUser          string
	SMTPPass          string
	SMTPAllowInsecure bool // test-only override for plain SMTP test harnesses
}

// NewMailerFromConfig constructs a ResendMailer, SMTPMailer, or LogMailer based on config.
// In prod, LogMailer is refused unless AllowLogInProd is explicitly enabled.
func NewMailerFromConfig(cfg MailerConfig) (Mailer, error) {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "" {
		mode = "auto"
	}
	from := strings.TrimSpace(cfg.FromEmail)
	if from == "" {
		from = DefaultFromEmail
	}
	isProd := strings.EqualFold(strings.TrimSpace(cfg.Env), "prod")

	if mode == "auto" {
		switch {
		case strings.TrimSpace(cfg.ResendAPIKey) != "":
			mode = "resend"
		case strings.TrimSpace(cfg.SMTPHost) != "":
			mode = "smtp"
		default:
			mode = "log"
		}
	}

	switch mode {
	case "resend":
		if strings.TrimSpace(cfg.ResendAPIKey) == "" {
			return nil, errors.New("VPRO_AUTH_RESEND_API_KEY is required when VPRO_AUTH_MAILER=resend")
		}
		return NewResendMailer(cfg.ResendAPIKey, from, cfg.ResendEndpoint, nil), nil
	case "smtp":
		if strings.TrimSpace(cfg.SMTPHost) == "" {
			return nil, errors.New("VPRO_AUTH_SMTP_HOST is required when VPRO_AUTH_MAILER=smtp")
		}
		port := cfg.SMTPPort
		if port <= 0 {
			port = DefaultSMTPPort
		}
		return NewSMTPMailer(cfg.SMTPHost, port, cfg.SMTPUser, cfg.SMTPPass, from, !cfg.SMTPAllowInsecure), nil
	case "log":
		if isProd && !cfg.AllowLogInProd {
			return nil, errors.New("LogMailer is disabled in prod (configure Resend or SMTP, or set VPRO_AUTH_ALLOW_LOG_MAILER=true explicitly)")
		}
		if isProd {
			log.Printf("vpro-auth warning: LogMailer is explicitly enabled in prod; password reset emails will NOT be delivered to users")
		}
		return NewLogMailer(nil), nil
	default:
		return nil, fmt.Errorf("VPRO_AUTH_MAILER must be \"auto\", \"resend\", \"smtp\", or \"log\" (got %q)", mode)
	}
}

func formatResetEmail(displayName, code string, expiresIn time.Duration) (subject, textBody, htmlBody string) {
	mins := int(expiresIn.Round(time.Minute).Minutes())
	if mins <= 0 {
		mins = 30
	}
	greeting := "Hello,"
	if trimmed := strings.TrimSpace(displayName); trimmed != "" {
		greeting = "Hello " + sanitizeHeaderValue(trimmed) + ","
	}
	subject = "Your VPro password reset code"
	textBody = fmt.Sprintf(
		"%s\n\nUse the code below to reset your VPro account password:\n\n    %s\n\nThis code expires in %d minutes and can be used once.\nIf you did not request a password reset, you can safely ignore this message.\n",
		greeting, code, mins,
	)
	htmlBody = fmt.Sprintf(
		`<p>%s</p><p>Use the code below to reset your VPro account password:</p><p style="font-size:24px;font-weight:700;letter-spacing:4px;font-family:monospace">%s</p><p>This code expires in %d minutes and can be used once. If you did not request a password reset, you can safely ignore this message.</p>`,
		html.EscapeString(greeting), html.EscapeString(code), mins,
	)
	return subject, textBody, htmlBody
}

func sanitizeHeaderValue(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.TrimSpace(v)
}

// ResendMailer delivers emails via the Resend HTTPS API (https://api.resend.com/emails).
type ResendMailer struct {
	apiKey   string
	from     string
	endpoint string
	client   *http.Client
}

// NewResendMailer creates a ResendMailer.
func NewResendMailer(apiKey, from, endpoint string, client *http.Client) *ResendMailer {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = DefaultResendEndpoint
	}
	if strings.TrimSpace(from) == "" {
		from = DefaultFromEmail
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &ResendMailer{
		apiKey:   strings.TrimSpace(apiKey),
		from:     strings.TrimSpace(from),
		endpoint: strings.TrimSpace(endpoint),
		client:   client,
	}
}

// SendPasswordReset posts a password reset email through the Resend HTTPS API.
func (m *ResendMailer) SendPasswordReset(ctx context.Context, toEmail, displayName, code string, expiresIn time.Duration) error {
	subject, textBody, htmlBody := formatResetEmail(displayName, code, expiresIn)
	payload := map[string]any{
		"from":    m.from,
		"to":      []string{toEmail},
		"subject": subject,
		"text":    textBody,
		"html":    htmlBody,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal resend payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return RedactError("create resend request", err, m.apiKey, code)
	}
	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return RedactError("resend API request failed", err, m.apiKey, code)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := RedactSecrets(strings.TrimSpace(string(respBody)), m.apiKey, code)
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return fmt.Errorf("resend API returned HTTP %d: %s", resp.StatusCode, msg)
	}
	return nil
}

// SMTPMailer delivers emails via SMTP with STARTTLS (default port 587).
type SMTPMailer struct {
	host       string
	port       int
	username   string
	password   string
	from       string
	requireTLS bool
	tlsConfig  *tls.Config
}

// NewSMTPMailer creates an SMTPMailer configured for STARTTLS delivery.
func NewSMTPMailer(host string, port int, username, password, from string, requireTLS bool) *SMTPMailer {
	if port <= 0 {
		port = DefaultSMTPPort
	}
	if strings.TrimSpace(from) == "" {
		from = DefaultFromEmail
	}
	return &SMTPMailer{
		host:       strings.TrimSpace(host),
		port:       port,
		username:   strings.TrimSpace(username),
		password:   password,
		from:       strings.TrimSpace(from),
		requireTLS: requireTLS,
	}
}

// SendPasswordReset connects to the SMTP server, upgrades via STARTTLS, authenticates if configured,
// and delivers the password reset email.
func (m *SMTPMailer) SendPasswordReset(ctx context.Context, toEmail, displayName, code string, expiresIn time.Duration) error {
	subject, textBody, _ := formatResetEmail(displayName, code, expiresIn)
	fromAddr := m.from
	if parsed, err := mail.ParseAddress(m.from); err == nil && parsed.Address != "" {
		fromAddr = parsed.Address
	}

	addr := net.JoinHostPort(m.host, strconv.Itoa(m.port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := m.tlsConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{
			ServerName: m.host,
			MinVersion: tls.VersionTLS12,
		}
	}

	var (
		conn net.Conn
		err  error
	)
	if m.port == 465 {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return RedactError("connect to SMTP server", err, m.password, code)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	}

	client, err := smtp.NewClient(conn, m.host)
	if err != nil {
		_ = conn.Close()
		return RedactError("initialize SMTP client", err, m.password, code)
	}
	defer func() {
		_ = client.Close()
	}()

	if m.port != 465 {
		hasStartTLS, _ := client.Extension("STARTTLS")
		if hasStartTLS {
			if err := client.StartTLS(tlsCfg); err != nil {
				return RedactError("SMTP STARTTLS handshake failed", err, m.password, code)
			}
		} else if m.requireTLS {
			return errors.New("SMTP server does not advertise STARTTLS")
		}
	}

	if m.username != "" {
		auth := smtp.PlainAuth("", m.username, m.password, m.host)
		if err := client.Auth(auth); err != nil {
			return RedactError("SMTP authentication failed", err, m.password, code)
		}
	}

	if err := client.Mail(fromAddr); err != nil {
		return RedactError("SMTP MAIL FROM failed", err, m.password, code)
	}
	if err := client.Rcpt(toEmail); err != nil {
		return RedactError("SMTP RCPT TO failed", err, m.password, code)
	}
	w, err := client.Data()
	if err != nil {
		return RedactError("SMTP DATA failed", err, m.password, code)
	}

	msg := strings.Join([]string{
		"From: " + sanitizeHeaderValue(m.from),
		"To: " + sanitizeHeaderValue(toEmail),
		"Subject: " + sanitizeHeaderValue(subject),
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"",
		textBody,
	}, "\r\n")
	if _, err := io.WriteString(w, msg); err != nil {
		_ = w.Close()
		return RedactError("write SMTP message body", err, m.password, code)
	}
	if err := w.Close(); err != nil {
		return RedactError("finalize SMTP message", err, m.password, code)
	}
	_ = client.Quit()
	return nil
}

// LogMailer writes password reset codes to a logger for local development and tests only.
type LogMailer struct {
	logf func(format string, args ...any)
}

// NewLogMailer creates a LogMailer. When logf is nil, standard log.Printf is used.
func NewLogMailer(logf func(format string, args ...any)) *LogMailer {
	if logf == nil {
		logf = log.Printf
	}
	return &LogMailer{logf: logf}
}

// SendPasswordReset emits the dev reset code to the configured log sink.
func (m *LogMailer) SendPasswordReset(_ context.Context, toEmail, _ string, code string, expiresIn time.Duration) error {
	m.logf("vpro-auth [dev LogMailer] password reset code for %s: %s (expires in %s)",
		toEmail, code, expiresIn.Round(time.Minute))
	return nil
}
