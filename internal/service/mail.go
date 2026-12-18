package service

// MailService (editor-style email sending): sends an email document
// through SMTP with the envelope from the document, renders the body
// through the site email theme (site/email.html), redirects every mail
// to the debug addresses when configured and logs every attempt.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	netmail "net/mail"
	"net/url"
	"strings"

	"golang.org/x/net/html"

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
type EmailRenderer func(ctx context.Context, document *core.Document, editables []core.DocumentEditable, bodyHTML string, data map[string]any) (string, error)

// EmailDocumentLookup reads the email document and its body editables
// (implemented by the document service).
type EmailDocumentLookup interface {
	Get(ctx context.Context, access core.UserAccess, id int64) (*core.Document, error)
	EmailBody(ctx context.Context, document *core.Document) ([]core.DocumentEditable, error)
}

// MailService sends email documents and keeps the log.
type MailService struct {
	config        Config
	sender        mail.Sender
	logs          EmailLogStore
	renderer      EmailRenderer
	documents     EmailDocumentLookup
	debugRedirect DebugRedirectProvider
	// events writes mail.sent / mail.failed to the event bus (optional).
	events func(ctx context.Context, name string, data map[string]any)
}

// SetEvents wires the event bus (mail.sent, mail.failed; recipient
// count only, no addresses).
func (s *MailService) SetEvents(emit func(ctx context.Context, name string, data map[string]any)) {
	s.events = emit
}

// DebugRedirectProvider resolves the effective debug recipients and
// their source ("env" or "studio"); empty recipients mean no redirect.
type DebugRedirectProvider func(ctx context.Context) (recipients []string, source string, err error)

// NewMailService wires the service; the renderer is optional (missing
// template falls back to a plain wrapper). Without an explicit debug
// provider the ENV configuration of the runtime config applies.
func NewMailService(config Config, sender mail.Sender, logs EmailLogStore, renderer EmailRenderer, documents EmailDocumentLookup) *MailService {
	return &MailService{config: config, sender: sender, logs: logs, renderer: renderer, documents: documents}
}

// SetDebugRedirect wires the effective debug redirect source (ENV has
// precedence; the studio value applies when no ENV is set).
func (s *MailService) SetDebugRedirect(provider DebugRedirectProvider) {
	s.debugRedirect = provider
}

// DebugRedirect resolves the effective debug recipients (nil when no
// redirect is active).
func (s *MailService) DebugRedirect(ctx context.Context) ([]string, error) {
	recipients, _, err := s.DebugRedirectSource(ctx)
	return recipients, err
}

// DebugRedirectSource resolves the effective debug recipients plus
// their origin ("env" or "studio") for the settings UI.
func (s *MailService) DebugRedirectSource(ctx context.Context) ([]string, string, error) {
	if s.debugRedirect != nil {
		return s.debugRedirect(ctx)
	}
	if s.config.MailDebugTo == "" {
		return nil, "", nil
	}
	recipients, err := ParseDebugRecipients(s.config.MailDebugTo)
	if err != nil {
		return nil, "", err
	}
	return recipients, "env", nil
}

// SendPlain sends one plain-text system message (security flows:
// login codes). It runs through the same debug redirect and log as
// document mail, so the studio mail log shows these sends too.
func (s *MailService) SendPlain(ctx context.Context, to, subject, body string) error {
	if !s.Enabled() {
		return fmt.Errorf("smtp is not configured")
	}
	// Login codes follow only the operator's environment redirect
	// (TONKAGO_MAIL_DEBUG_TO), never the studio setting: a studio user
	// with settings rights must not receive other users' codes.
	recipients := []string{to}
	if s.config.MailDebugTo != "" {
		debugRecipients, err := ParseDebugRecipients(s.config.MailDebugTo)
		if err != nil {
			return err
		}
		recipients = debugRecipients
	}
	message := mail.Message{
		From: s.config.SMTPFrom, To: recipients, Subject: subject,
		HTMLBody: "<pre style=\"white-space:pre-wrap;font-family:inherit\">" + html.EscapeString(body) + "</pre>",
	}
	_, err := s.deliver(ctx, nil, nil, message, true)
	return err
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
	document, err := s.documents.Get(ctx, access, documentID)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	if document == nil {
		return store.EmailLogEntry{}, core.ErrNotFound
	}
	if err := requireRight(access, core.ElementDocument, document.Path, core.RightPublish); err != nil {
		return store.EmailLogEntry{}, err
	}
	var recipients []string
	if testTo != "" {
		recipients = parseAddresses(testTo)
		if len(recipients) == 0 {
			return store.EmailLogEntry{}, fmt.Errorf("%w: keine Empfänger", core.ErrInvalid)
		}
		for _, recipient := range recipients {
			if !validMailbox(recipient) {
				return store.EmailLogEntry{}, fmt.Errorf("%w: ungültige Testadresse", core.ErrInvalid)
			}
		}
		if len(recipients) > 5 {
			return store.EmailLogEntry{}, fmt.Errorf("%w: maximal 5 Test-Empfänger", core.ErrInvalid)
		}
	}
	return s.sendDocument(ctx, &userID, documentID, recipients, nil, nil, false, mailExtras{})
}

// SendSystemDocument sends a published email document to explicitly selected
// recipients. Callers must authorize and protect the operation themselves.
func (s *MailService) SendSystemDocument(ctx context.Context, documentID int64, recipients []string, bcc []string, data map[string]any) (store.EmailLogEntry, error) {
	if len(recipients) == 0 {
		return store.EmailLogEntry{}, fmt.Errorf("%w: keine Empfänger", core.ErrInvalid)
	}
	for _, recipient := range append(append([]string{}, recipients...), bcc...) {
		if !validMailbox(recipient) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: ungültige Empfängeradresse", core.ErrInvalid)
		}
	}
	return s.sendDocument(ctx, nil, documentID, recipients, bcc, data, true, mailExtras{})
}

// maxAttachmentBytes caps the attachments of one mail together.
const maxAttachmentBytes = 20 << 20

// SystemMail is a system send of an e-mail document with the options
// of site forms: document by path, reply-to and attachments.
type SystemMail struct {
	DocumentID   int64
	DocumentPath string
	Recipients   []string
	Bcc          []string
	ReplyTo      []string
	Data         map[string]any
	Attachments  []mail.Attachment
}

type mailExtras struct {
	replyTo     []string
	attachments []mail.Attachment
}

// SendSystemMail sends a published e-mail document with the system
// identity (forms, bundles).
func (s *MailService) SendSystemMail(ctx context.Context, message SystemMail) (store.EmailLogEntry, error) {
	documentID := message.DocumentID
	if documentID < 1 && message.DocumentPath != "" {
		lookup, ok := s.documents.(interface {
			GetByPath(ctx context.Context, access core.UserAccess, path string) (*core.Document, error)
		})
		if !ok {
			return store.EmailLogEntry{}, fmt.Errorf("%w: e-mail document lookup by path unavailable", core.ErrInvalid)
		}
		document, err := lookup.GetByPath(ctx, core.UserAccess{IsAdmin: true}, message.DocumentPath)
		if err != nil {
			return store.EmailLogEntry{}, err
		}
		if document == nil {
			return store.EmailLogEntry{}, fmt.Errorf("%w: e-mail document %s not found", core.ErrNotFound, message.DocumentPath)
		}
		documentID = document.ID
	}
	if len(message.Recipients) == 0 {
		return store.EmailLogEntry{}, fmt.Errorf("%w: keine Empfänger", core.ErrInvalid)
	}
	for _, recipient := range append(append(append([]string{}, message.Recipients...), message.Bcc...), message.ReplyTo...) {
		if !validMailbox(recipient) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: ungültige Empfängeradresse", core.ErrInvalid)
		}
	}
	total := 0
	for _, attachment := range message.Attachments {
		total += len(attachment.Data)
	}
	if total > maxAttachmentBytes {
		return store.EmailLogEntry{}, fmt.Errorf("%w: Anhänge zu gross (max. 20 MiB)", core.ErrInvalid)
	}
	return s.sendDocument(ctx, nil, documentID, message.Recipients, message.Bcc, message.Data, true,
		mailExtras{replyTo: message.ReplyTo, attachments: message.Attachments})
}

func (s *MailService) sendDocument(ctx context.Context, userID *int64, documentID int64, recipients []string, bcc []string, data map[string]any, system bool, extras mailExtras) (store.EmailLogEntry, error) {
	if !s.Enabled() {
		return store.EmailLogEntry{}, fmt.Errorf("%w: SMTP ist nicht konfiguriert (TONKAGO_SMTP_HOST)", core.ErrInvalid)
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
	if system && !document.Published {
		return store.EmailLogEntry{}, fmt.Errorf("%w: E-Mail-Dokument ist nicht veröffentlicht", core.ErrInvalid)
	}

	if recipients == nil {
		recipients = parseAddresses(document.EmailTo)
	}
	if len(recipients) == 0 {
		return store.EmailLogEntry{}, fmt.Errorf("%w: keine Empfänger", core.ErrInvalid)
	}
	for _, recipient := range append(append([]string{}, recipients...), bcc...) {
		if !validMailbox(recipient) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: ungültiger Empfänger", core.ErrInvalid)
		}
	}
	from := document.EmailFrom
	if from == "" {
		from = s.config.SMTPFrom
	}
	if from == "" {
		return store.EmailLogEntry{}, fmt.Errorf("%w: Absender fehlt (Dokument oder TONKAGO_SMTP_FROM)", core.ErrInvalid)
	}
	if strings.ContainsAny(from+document.EmailSubject+document.EmailReplyTo, "\r\n") {
		return store.EmailLogEntry{}, fmt.Errorf("%w: ungültiger E-Mail-Header", core.ErrInvalid)
	}
	recipients, err = s.deliveryRecipients(ctx, recipients)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	bcc, err = s.deliveryRecipients(ctx, bcc)
	if err != nil {
		return store.EmailLogEntry{}, err
	}

	bodyHTML, err := s.renderBody(ctx, document, data)
	if err != nil {
		return store.EmailLogEntry{}, err
	}

	replyTo := parseAddresses(document.EmailReplyTo)
	if len(extras.replyTo) > 0 {
		replyTo = extras.replyTo
	}
	message := mail.Message{
		From:        from,
		To:          recipients,
		Bcc:         bcc,
		ReplyTo:     replyTo,
		Subject:     ApplyPlaceholders(document.EmailSubject, data, false),
		HTMLBody:    bodyHTML,
		Attachments: extras.attachments,
	}
	return s.deliver(ctx, &document.ID, userID, message, system)
}

func (s *MailService) deliveryRecipients(ctx context.Context, recipients []string) ([]string, error) {
	debugRecipients, err := s.DebugRedirect(ctx)
	if err != nil {
		return nil, err
	}
	if len(debugRecipients) == 0 {
		return recipients, nil
	}
	return debugRecipients, nil
}

// ParseDebugRecipients splits and validates a comma separated debug
// address list.
func ParseDebugRecipients(value string) ([]string, error) {
	recipients := strings.Split(value, ",")
	for i, recipient := range recipients {
		recipients[i] = strings.TrimSpace(recipient)
		if !validMailbox(recipients[i]) {
			return nil, fmt.Errorf("%w: ungültige Mail-Debug-Adresse", core.ErrInvalid)
		}
	}
	return recipients, nil
}

// DefaultFrom is the sender of mails without their own sender address.
func (s *MailService) DefaultFrom() string { return s.config.SMTPFrom }

// PreparedMail is the checked envelope of an e-mail document and its
// renderer, for callers that render now and send later (bundles).
type PreparedMail struct {
	From    string
	ReplyTo []string
	Render  func(ctx context.Context, data map[string]any) (subject, html string, err error)
}

// Prepare checks the envelope of an e-mail document and loads its
// content once; Render then produces one mail per recipient.
func (s *MailService) Prepare(ctx context.Context, document *core.Document) (*PreparedMail, error) {
	from := document.EmailFrom
	if from == "" {
		from = s.config.SMTPFrom
	}
	if !validMailbox(from) || strings.ContainsAny(document.EmailSubject, "\r\n") {
		return nil, fmt.Errorf("%w: Absender oder Betreff der E-Mail ist ungültig", core.ErrInvalid)
	}
	replyTo := parseAddresses(document.EmailReplyTo)
	for _, address := range replyTo {
		if !validMailbox(address) {
			return nil, fmt.Errorf("%w: ungültige Antwortadresse", core.ErrInvalid)
		}
	}
	editables, err := s.documents.EmailBody(ctx, document)
	if err != nil {
		return nil, fmt.Errorf("load email editables: %w", err)
	}
	return &PreparedMail{From: from, ReplyTo: replyTo, Render: func(ctx context.Context, data map[string]any) (string, string, error) {
		body, err := s.renderBodyWithEditables(ctx, document, editables, data)
		if err != nil {
			return "", "", err
		}
		return ApplyPlaceholders(document.EmailSubject, data, false), body, nil
	}}, nil
}

// RenderedMail is one finished mail to one recipient.
type RenderedMail struct {
	DocumentID      int64
	From            string
	To              string
	ReplyTo         []string
	Subject         string
	HTML            string
	ListUnsubscribe string
}

// SendRendered sends a finished mail with the system identity; debug
// redirect and mail log apply like for every other mail.
func (s *MailService) SendRendered(ctx context.Context, message RenderedMail) (store.EmailLogEntry, error) {
	if !s.Enabled() {
		return store.EmailLogEntry{}, fmt.Errorf("%w: SMTP ist nicht konfiguriert (TONKAGO_SMTP_HOST)", core.ErrInvalid)
	}
	if strings.ContainsAny(message.Subject, "\r\n") {
		return store.EmailLogEntry{}, fmt.Errorf("%w: ungültiger E-Mail-Header", core.ErrInvalid)
	}
	for _, address := range append([]string{message.From, message.To}, message.ReplyTo...) {
		if !validMailbox(address) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: ungültige E-Mail-Adresse", core.ErrInvalid)
		}
	}
	recipients, err := s.deliveryRecipients(ctx, []string{message.To})
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	var documentID *int64
	if message.DocumentID > 0 {
		documentID = &message.DocumentID
	}
	return s.deliver(ctx, documentID, nil, mail.Message{
		From: message.From, To: recipients, ReplyTo: message.ReplyTo,
		Subject: message.Subject, HTMLBody: message.HTML, ListUnsubscribe: message.ListUnsubscribe,
	}, true)
}

func (s *MailService) deliver(ctx context.Context, documentID, userID *int64, message mail.Message, system bool) (store.EmailLogEntry, error) {
	err := s.sender.Send(ctx, mail.Config{
		Host:     s.config.SMTPHost,
		Port:     s.config.SMTPPort,
		Username: s.config.SMTPUsername,
		Password: s.config.SMTPPassword,
		// RequireTLS: see Config.SMTPRequireTLS.
		RequireTLS: s.config.SMTPRequireTLS,
	}, message)

	entry := store.EmailLogEntry{
		DocumentID: documentID,
		Subject:    message.Subject,
		Recipients: message.To,
		SentBy:     userID,
		Status:     "sent",
	}
	if system {
		actor := "system"
		entry.ActorKind = &actor
	}
	if err != nil {
		entry.Status = "error"
		var unknown *mail.DeliveryUnknown
		if errors.As(err, &unknown) {
			entry.Status = "unknown"
		}
		entry.Error = err.Error()
	}
	inserted, logErr := s.logs.Insert(ctx, entry)
	if s.events != nil {
		name := "mail.sent"
		if entry.Status != "sent" {
			name = "mail.failed"
		}
		subject := entry.Subject
		if runes := []rune(subject); len(runes) > 200 {
			subject = string(runes[:200])
		}
		s.events(ctx, name, map[string]any{"document_id": documentID, "subject": subject,
			"recipients": len(entry.Recipients), "status": entry.Status, "system": system})
	}
	if logErr != nil {
		if err == nil {
			return inserted, &mail.DeliveryUnknown{Err: fmt.Errorf("message accepted but email log failed: %w", logErr)}
		}
		return inserted, errors.Join(err, fmt.Errorf("write email log: %w", logErr))
	}
	return inserted, err
}

// renderBody wraps the email body editables with the theme template
// (site/email.html) when available.
func (s *MailService) renderBody(ctx context.Context, document *core.Document, data map[string]any) (string, error) {
	editables, err := s.documents.EmailBody(ctx, document)
	if err != nil {
		return "", fmt.Errorf("load email editables: %w", err)
	}
	return s.renderBodyWithEditables(ctx, document, editables, data)
}

func (s *MailService) renderBodyWithEditables(ctx context.Context, document *core.Document, editables []core.DocumentEditable, data map[string]any) (string, error) {
	var builder strings.Builder
	for _, editable := range editables {
		var payload struct {
			Text string `json:"text"`
		}
		if err := decodeLoose(editable.Data, &payload); err != nil {
			return "", fmt.Errorf("decode email editable %s: %w", editable.Name, err)
		}
		if strings.TrimSpace(payload.Text) != "" {
			builder.WriteString(payload.Text)
			builder.WriteString("\n")
		}
	}
	body := ApplyPlaceholders(builder.String(), data, true)
	if s.renderer == nil {
		if strings.HasPrefix(document.Template, "site/emails/") {
			return "", fmt.Errorf("email template renderer is not configured")
		}
		return fmt.Sprintf("<html><body><h1>%s</h1>\n%s\n</body></html>",
			escapeHTML(document.EmailSubject), body), nil
	}
	rendered, err := s.renderer(ctx, document, editables, body, data)
	if err != nil {
		return "", fmt.Errorf("render email: %w", err)
	}
	if strings.HasPrefix(document.Template, "site/emails/") {
		if err := validateEmailURLs(rendered); err != nil {
			return "", err
		}
	}
	return rendered, nil
}

func validMailbox(value string) bool {
	at := strings.LastIndexByte(value, '@')
	if len(value) > 254 || at <= 0 || at == len(value)-1 || strings.ContainsAny(value, "\r\n") {
		return false
	}
	address, err := netmail.ParseAddress(value)
	return err == nil && address.Address == value
}

func validateEmailURLs(body string) error {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("parse email HTML: %w", err)
	}
	var visit func(*html.Node) error
	visit = func(node *html.Node) error {
		if node.Type == html.ElementNode && (node.Data == "a" || node.Data == "img") {
			for _, attr := range node.Attr {
				if node.Data == "a" && attr.Key != "href" || node.Data == "img" && attr.Key != "src" {
					continue
				}
				value := strings.TrimSpace(attr.Val)
				if value == "" || node.Data == "a" && strings.HasPrefix(value, "#") {
					continue
				}
				parsed, err := url.Parse(value)
				if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
					if err == nil && node.Data == "a" && (parsed.Scheme == "mailto" || parsed.Scheme == "tel") {
						continue
					}
					return fmt.Errorf("%w: E-Mail-Links und Bilder benötigen eine absolute URL", core.ErrInvalid)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(root)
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
