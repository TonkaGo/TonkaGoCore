// Package mail sends emails via plain SMTP (editor-style mail
// sending): envelope from/to/replyTo, HTML body, optional authentication
// and STARTTLS, debug redirection to fixed addresses.
package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Attachment is one file sent with a message.
type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

// Message is one outgoing email.
type Message struct {
	From string
	To   []string
	// Cc receives visible copies.
	Cc []string
	// Bcc receives blind copies: envelope recipients only, never a
	// Bcc header (renderRFC822 omits it on purpose).
	Bcc      []string
	ReplyTo  []string
	Subject  string
	HTMLBody string
	// ListUnsubscribe is the https address behind the unsubscribe button
	// of mail programs (RFC 8058); it must accept a one-click POST.
	ListUnsubscribe string
	// Attachments are added as multipart/mixed parts.
	Attachments []Attachment
	// SkipTLS turns STARTTLS off for hosts without certificate support
	// (local mailcatcher setups).
	SkipTLS bool
	// SkipAuth skips authentication even with credentials configured.
	SkipAuth bool
}

// Config carries the SMTP connection settings.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	// RequireTLS fails the send when the server offers no STARTTLS
	// (unless the message sets SkipTLS for a local catcher).
	RequireTLS bool
}

// Sender sends one message over SMTP.
type Sender interface {
	Send(ctx context.Context, config Config, message Message) error
}

// DeliveryUnknown indicates that the SMTP server may have accepted the
// message even though its final acknowledgement was not received.
type DeliveryUnknown struct {
	Err error
}

func (e *DeliveryUnknown) Error() string { return "smtp delivery outcome unknown: " + e.Err.Error() }
func (e *DeliveryUnknown) Unwrap() error { return e.Err }

type smtpSender struct{}

// NewSender returns the SMTP implementation.
func NewSender() Sender {
	return smtpSender{}
}

// Send delivers one message (STARTTLS when the server offers it and
// SkipTLS is unset; AUTH PLAIN when credentials are set).
func (smtpSender) Send(ctx context.Context, config Config, message Message) error {
	if config.Host == "" {
		return fmt.Errorf("smtp host is not configured")
	}
	if len(message.To) == 0 {
		return fmt.Errorf("no recipients")
	}
	addr := fmt.Sprintf("%s:%d", config.Host, config.Port)
	if config.Port == 0 {
		addr = config.Host
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = config.Host
	}

	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	deadline := time.Now().Add(30 * time.Second)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("smtp deadline: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer func() { _ = client.Close() }()

	if !message.SkipTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
				return fmt.Errorf("starttls: %w", err)
			}
		} else if config.RequireTLS {
			return fmt.Errorf("smtp server offers no STARTTLS (set TONKAGO_SMTP_REQUIRE_TLS=false only for a local mail catcher)")
		}
	}
	if config.Username != "" && !message.SkipAuth {
		auth := smtp.PlainAuth("", config.Username, config.Password, host)
		if ok, _ := client.Extension("AUTH"); ok {
			if err := client.Auth(auth); err != nil {
				return fmt.Errorf("smtp auth: %w", err)
			}
		}
	}
	if err := client.Mail(message.From); err != nil {
		return fmt.Errorf("smtp from: %w", err)
	}
	for _, recipient := range slices.Concat(message.To, message.Cc, message.Bcc) {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("smtp rcpt %s: %w", recipient, err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := writer.Write(renderRFC822(message)); err != nil {
		return fmt.Errorf("write message: %w", err)
	}
	if err := writer.Close(); err != nil {
		var reply *textproto.Error
		if errors.As(err, &reply) && reply.Code >= 400 && reply.Code <= 599 {
			return fmt.Errorf("smtp data rejected: %w", err)
		}
		return &DeliveryUnknown{Err: fmt.Errorf("smtp data acknowledgement: %w", err)}
	}
	if err := client.Quit(); err != nil {
		slog.Warn("smtp quit failed after message acceptance", "error", err)
	}
	return nil
}

// renderRFC822 builds the wire format: UTF-8 headers with encoded
// subject, base64 HTML body; with attachments a multipart/mixed
// message whose first part is the HTML body.
func renderRFC822(message Message) []byte {
	var out strings.Builder
	from := encodeHeaderWord(message.From)
	out.WriteString("From: " + from + "\r\n")
	out.WriteString("To: " + strings.Join(message.To, ", ") + "\r\n")
	if len(message.Cc) > 0 {
		out.WriteString("Cc: " + strings.Join(message.Cc, ", ") + "\r\n")
	}
	if len(message.ReplyTo) > 0 {
		out.WriteString("Reply-To: " + strings.Join(message.ReplyTo, ", ") + "\r\n")
	}
	out.WriteString("Subject: " + encodeHeaderWord(message.Subject) + "\r\n")
	// Date and Message-ID belong to every mail (RFC 5322); spam filters
	// mark mails without them.
	out.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	out.WriteString("Message-ID: <" + randomBoundary() + "@" + senderDomain(message.From) + ">\r\n")
	if validListUnsubscribe(message.ListUnsubscribe) {
		out.WriteString("List-Unsubscribe: <" + message.ListUnsubscribe + ">\r\n")
		out.WriteString("List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n")
	}
	out.WriteString("MIME-Version: 1.0\r\n")
	if len(message.Attachments) == 0 {
		out.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
		out.WriteString("Content-Transfer-Encoding: base64\r\n")
		out.WriteString("\r\n")
		writeBase64(&out, []byte(message.HTMLBody))
		return []byte(out.String())
	}
	boundary := "tonkago-" + randomBoundary()
	out.WriteString("Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n")
	out.WriteString("\r\n")
	out.WriteString("--" + boundary + "\r\n")
	out.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
	out.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	writeBase64(&out, []byte(message.HTMLBody))
	for _, attachment := range message.Attachments {
		contentType := attachment.ContentType
		if contentType == "" || strings.ContainsAny(contentType, "\r\n\";") {
			contentType = "application/octet-stream"
		}
		name := attachmentName(attachment.Filename)
		out.WriteString("--" + boundary + "\r\n")
		out.WriteString("Content-Type: " + contentType + "; name=\"" + name + "\"\r\n")
		out.WriteString("Content-Disposition: attachment; filename=\"" + name + "\"\r\n")
		out.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
		writeBase64(&out, attachment.Data)
	}
	out.WriteString("--" + boundary + "--\r\n")
	return []byte(out.String())
}

// senderDomain is the domain of the sender address (Message-ID).
func senderDomain(from string) string {
	if address, err := netmail.ParseAddress(from); err == nil {
		from = address.Address
	}
	domain := from[strings.LastIndexByte(from, '@')+1:]
	for _, char := range domain {
		if char != '.' && char != '-' && (char < '0' || char > '9') && (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') {
			return "localhost"
		}
	}
	if domain == "" {
		return "localhost"
	}
	return domain
}

// validListUnsubscribe accepts absolute web addresses that are safe in a
// header line.
func validListUnsubscribe(raw string) bool {
	if raw == "" || len(raw) > 800 || strings.ContainsAny(raw, "<>\" \t\r\n") {
		return false
	}
	target, err := url.Parse(raw)
	return err == nil && (target.Scheme == "https" || target.Scheme == "http") && target.Host != ""
}

func writeBase64(out *strings.Builder, data []byte) {
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 76 {
		out.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	out.WriteString(encoded + "\r\n")
}

func randomBoundary() string {
	random := make([]byte, 18)
	if _, err := rand.Read(random); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return base64.RawURLEncoding.EncodeToString(random)
}

// attachmentName keeps a header-safe filename (RFC 2047 for non-ASCII,
// no quotes or line breaks).
func attachmentName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '"' || r == '\\' {
			return -1
		}
		return r
	}, name)
	if name == "" {
		name = "attachment"
	}
	return encodeHeaderWord(name)
}

// encodeHeaderWord encodes non-ASCII header content (RFC 2047).
func encodeHeaderWord(value string) string {
	ascii := true
	for _, char := range value {
		if char > 127 {
			ascii = false
			break
		}
	}
	if ascii {
		return value
	}
	return "=?utf-8?B?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
}
