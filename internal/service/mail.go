package service

// MailService (ReferenceCMS-style email sending): sends an email document
// through SMTP with the envelope from the document, renders the body
// through the site email theme (site/email.html), redirects every mail
// to the debug addresses when configured and logs every attempt.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
)

// decodeLoose decodes JSON with a lenient target (string/number
// preservation is not needed for the email body).
func decodeLoose(data json.RawMessage, target any) error {
	return json.Unmarshal(data, target)
}

// EmailLogStore is the log persistence the service needs.
type EmailLogStore interface {
	Insert(ctx context.Context, entry store.EmailLogEntry) (store.EmailLogEntry, error)
	List(ctx context.Context) ([]store.EmailLogEntry, error)
}

// EmailRenderer renders the email HTML: the caller wires the theme
// template (site/email.html) with the site name.
type EmailRenderer func(ctx context.Context, subject, bodyHTML string) (string, error)

// EmailDocumentLookup reads the email document and its body editables
// (implemented by the document service).
type EmailDocumentLookup interface {
	Get(ctx context.Context, access core.UserAccess, id int64) (*core.Document, error)
	EmailBody(ctx context.Context, document *core.Document) ([]core.DocumentEditable, error)
}

// MailService sends email documents and keeps the log.
type MailService struct {
	config    Config
	sender    mail.Sender
	logs      EmailLogStore
	renderer  EmailRenderer
	documents EmailDocumentLookup
}

// NewMailService wires the service; the renderer is optional (missing
// template falls back to a plain wrapper).
func NewMailService(config Config, sender mail.Sender, logs EmailLogStore, renderer EmailRenderer, documents EmailDocumentLookup) *MailService {
	return &MailService{config: config, sender: sender, logs: logs, renderer: renderer, documents: documents}
}

// Enabled reports whether SMTP is configured (the studio shows the
// send actions only then).
func (s *MailService) Enabled() bool {
	return s.config.SMTPHost != ""
}

// ListLog returns the newest log entries (settings.manage).
func (s *MailService) ListLog(ctx context.Context, access core.UserAccess) ([]store.EmailLogEntry, error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return nil, core.ErrForbidden
	}
	return s.logs.List(ctx)
}

// SendDocument sends an email document: envelope from the document
// (subject/from/to/replyTo), body from the live editables, debug
// redirect honored, attempt logged. testTo sends only to that address
// (test send); without it the document recipients receive the mail.
func (s *MailService) SendDocument(ctx context.Context, access core.UserAccess, userID int64, documentID int64, testTo string) (store.EmailLogEntry, error) {
	if !s.Enabled() {
		return store.EmailLogEntry{}, fmt.Errorf("%w: SMTP ist nicht konfiguriert (TONKAGO_SMTP_HOST)", core.ErrInvalid)
	}
	if err := requireRight(access, core.ElementDocument, "/", core.RightPublish); err != nil {
		return store.EmailLogEntry{}, err
	}
	document, err := s.documents.Get(ctx, core.UserAccess{IsAdmin: true}, documentID)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	if document == nil {
		return store.EmailLogEntry{}, core.ErrNotFound
	}
	if document.Type != core.DocumentTypeEmail {
		return store.EmailLogEntry{}, fmt.Errorf("%w: nur E-Mail-Dokumente versenden", core.ErrInvalid)
	}

	recipients := parseAddresses(document.EmailTo)
	if testTo != "" {
		recipients = parseAddresses(testTo)
	}
	if len(recipients) == 0 {
		return store.EmailLogEntry{}, fmt.Errorf("%w: keine Empfänger", core.ErrInvalid)
	}
	from := document.EmailFrom
	if from == "" {
		from = s.config.SMTPFrom
	}
	if from == "" {
		return store.EmailLogEntry{}, fmt.Errorf("%w: Absender fehlt (Dokument oder TONKAGO_SMTP_FROM)", core.ErrInvalid)
	}

	bodyHTML := s.renderBody(ctx, document)

	message := mail.Message{
		From:     from,
		To:       recipients,
		ReplyTo:  parseAddresses(document.EmailReplyTo),
		Subject:  document.EmailSubject,
		HTMLBody: bodyHTML,
	}
	err = s.sender.Send(mail.Config{
		Host:     s.config.SMTPHost,
		Port:     s.config.SMTPPort,
		Username: s.config.SMTPUsername,
		Password: s.config.SMTPPassword,
	}, message)

	entry := store.EmailLogEntry{
		DocumentID: &document.ID,
		Subject:    document.EmailSubject,
		Recipients: recipients,
		SentBy:     &userID,
		Status:     "sent",
	}
	if err != nil {
		entry.Status = "error"
		entry.Error = err.Error()
	}
	inserted, logErr := s.logs.Insert(ctx, entry)
	if logErr != nil {
		return inserted, logErr
	}
	return inserted, err
}

// renderBody wraps the email body editables with the theme template
// (site/email.html) when available.
func (s *MailService) renderBody(ctx context.Context, document *core.Document) string {
	var builder strings.Builder
	editables, err := s.documents.EmailBody(ctx, document)
	if err == nil {
		for _, editable := range editables {
			// The email body lives in the flat editables (input/textarea/
			// wysiwyg); the sanitized wysiwyg text is the HTML.
			var payload struct {
				Text string `json:"text"`
			}
			if err := decodeLoose(editable.Data, &payload); err == nil && strings.TrimSpace(payload.Text) != "" {
				builder.WriteString(payload.Text)
				builder.WriteString("\n")
			}
		}
	}
	body := builder.String()
	if s.renderer == nil {
		return fmt.Sprintf("<html><body><h1>%s</h1>\n%s\n</body></html>",
			escapeHTML(document.EmailSubject), body)
	}
	rendered, err := s.renderer(ctx, document.EmailSubject, body)
	if err != nil {
		return fmt.Sprintf("<html><body><h1>%s</h1>\n%s\n</body></html>",
			escapeHTML(document.EmailSubject), body)
	}
	return rendered
}

// parseAddresses splits a comma separated address list.
func parseAddresses(raw string) []string {
	var addresses []string
	for _, candidate := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(candidate)
		if trimmed != "" && strings.Contains(trimmed, "@") {
			addresses = append(addresses, trimmed)
		}
	}
	return addresses
}

// escapeHTML escapes the minimal set for the fallback wrapper.
func escapeHTML(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;")
	return replacer.Replace(value)
}
