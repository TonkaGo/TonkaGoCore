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
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"
	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// decodeLoose decodes JSON with a lenient target (string/number
// preservation is not needed for the email body).
func decodeLoose(data json.RawMessage, target any) error {
	return json.Unmarshal(data, target)
}

// EmailLogStore is the log persistence the service needs.
type EmailLogStore interface {
	Insert(ctx context.Context, entry store.EmailLogEntry) (store.EmailLogEntry, error)
	List(ctx context.Context, filter store.EmailLogFilter) ([]store.EmailLogEntry, int64, error)
	Get(ctx context.Context, id int64) (*store.EmailLogEntry, error)
	DeleteOld(ctx context.Context, keep int64, olderThan time.Time) (int64, error)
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
	mailSite      func(context.Context, int64) (*core.Site, error)
	config        Config
	sender        mail.Sender
	logs          EmailLogStore
	renderer      EmailRenderer
	documents     EmailDocumentLookup
	debugRedirect DebugRedirectProvider
	// events writes mail.sent / mail.failed to the event bus (optional).
	events func(ctx context.Context, name string, data map[string]any)
	// siteSender resolves the default sender of a site ("" = none).
	siteSender func(ctx context.Context, siteID int64) (string, error)
	// documentSite resolves the site an email document belongs to.
	documentSite func(ctx context.Context, document *core.Document) (*core.Site, error)
	retention    func(ctx context.Context) MailLogRetention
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
	_, err := s.deliver(ctx, nil, nil, message, true, mailLogDetails{hideContent: true}, "")
	return err
}

// Enabled reports whether SMTP is configured (the studio shows the
// send actions only then).
func (s *MailService) Enabled() bool {
	return s.config.profiles != nil || s.config.SMTPHost != ""
}

// SendDocument sends an email document: envelope from the document
// (subject/from/to/cc/bcc/replyTo), body from the live editables, debug
// redirect honored, attempt logged. testTo sends only to that address
// (test send); without it the document recipients receive the mail.
//
// confirmed (optional) are the addresses the user agreed to; the send is
// refused when the document has others by now.
func (s *MailService) SendDocument(ctx context.Context, access core.UserAccess, userID int64, documentID int64, testTo string, confirmed *ConfirmedRecipients) (store.EmailLogEntry, error) {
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
			return store.EmailLogEntry{}, fmt.Errorf("%w: no recipients", core.ErrInvalid)
		}
		for _, recipient := range recipients {
			if !validMailbox(recipient) {
				return store.EmailLogEntry{}, fmt.Errorf("%w: invalid test address", core.ErrInvalid)
			}
		}
		if len(recipients) > 5 {
			return store.EmailLogEntry{}, fmt.Errorf("%w: maximum 5 test recipients", core.ErrInvalid)
		}
	}
	if testTo == "" && confirmed != nil && !confirmed.match(*document) {
		return store.EmailLogEntry{}, fmt.Errorf("%w: The recipients have changed in the meantime, please reload and check the document", core.ErrConflict)
	}
	return s.sendDocument(ctx, &userID, documentID, recipients, nil, false, mailExtras{test: testTo != "", access: &access})
}

// ConfirmedRecipients are the envelope addresses a user confirmed.
type ConfirmedRecipients struct {
	To  string `json:"to"`
	Cc  string `json:"cc"`
	Bcc string `json:"bcc"`
}

func (c ConfirmedRecipients) match(document core.Document) bool {
	return slices.Equal(parseAddresses(c.To), parseAddresses(document.EmailTo)) &&
		slices.Equal(parseAddresses(c.Cc), parseAddresses(document.EmailCc)) &&
		slices.Equal(parseAddresses(c.Bcc), parseAddresses(document.EmailBcc))
}

// SendSystemDocument sends a published email document to explicitly selected
// recipients. Callers must authorize and protect the operation themselves.
func (s *MailService) SendSystemDocument(ctx context.Context, documentID int64, recipients []string, bcc []string, data map[string]any) (store.EmailLogEntry, error) {
	if len(recipients) == 0 {
		return store.EmailLogEntry{}, fmt.Errorf("%w: no recipients", core.ErrInvalid)
	}
	for _, recipient := range append(append([]string{}, recipients...), bcc...) {
		if !validMailbox(recipient) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: invalid recipient address", core.ErrInvalid)
		}
	}
	return s.sendDocument(ctx, nil, documentID, recipients, data, true, mailExtras{bcc: bcc})
}

// maxAttachmentBytes caps the attachments of one mail together.
const maxAttachmentBytes = 20 << 20

// SystemMail is a system send of an e-mail document with the options
// of site forms: document by path, reply-to and attachments.
type SystemMail struct {
	Profile      string
	DocumentID   int64
	DocumentPath string
	// Recipients, Cc, Bcc and ReplyTo replace the addresses of the
	// document; an empty list keeps them.
	Recipients  []string
	Cc          []string
	Bcc         []string
	ReplyTo     []string
	Data        map[string]any
	Attachments []mail.Attachment
}

// mailExtras are the values of one send that replace the document's.
type mailExtras struct {
	access      *core.UserAccess
	profile     string
	cc, bcc     []string
	replyTo     []string
	attachments []mail.Attachment
	// test sends only to the given recipients, without copies.
	test bool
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
	for _, recipient := range slices.Concat(message.Recipients, message.Cc, message.Bcc, message.ReplyTo) {
		if !validMailbox(recipient) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: invalid recipient address", core.ErrInvalid)
		}
	}
	total := 0
	for _, attachment := range message.Attachments {
		total += len(attachment.Data)
	}
	if total > maxAttachmentBytes {
		return store.EmailLogEntry{}, fmt.Errorf("%w: Attachments too large (max. 20 MiB)", core.ErrInvalid)
	}
	return s.sendDocument(ctx, nil, documentID, message.Recipients, message.Data, true,
		mailExtras{profile: message.Profile, cc: message.Cc, bcc: message.Bcc, replyTo: message.ReplyTo, attachments: message.Attachments})
}

func (s *MailService) sendDocument(ctx context.Context, userID *int64, documentID int64, recipients []string, data map[string]any, system bool, extras mailExtras) (store.EmailLogEntry, error) {
	if !s.Enabled() {
		return store.EmailLogEntry{}, fmt.Errorf("%w: SMTP is not configured (TONKAGO_SMTP_HOST)", core.ErrInvalid)
	}
	document, err := s.documents.Get(ctx, core.UserAccess{IsAdmin: true}, documentID)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	if document == nil {
		return store.EmailLogEntry{}, core.ErrNotFound
	}
	if document.Type != core.DocumentTypeEmail {
		return store.EmailLogEntry{}, fmt.Errorf("%w: only email documents can be sent", core.ErrInvalid)
	}
	if system && !document.Published {
		return store.EmailLogEntry{}, fmt.Errorf("%w: The email document is not published", core.ErrInvalid)
	}

	// The addresses of the document are the default; the caller
	// (controller, form, bundle) may replace each of them.
	if len(recipients) == 0 {
		recipients = parseAddresses(document.EmailTo)
	}
	cc, bcc := extras.cc, extras.bcc
	if !extras.test {
		if len(cc) == 0 {
			cc = parseAddresses(document.EmailCc)
		}
		if len(bcc) == 0 {
			bcc = parseAddresses(document.EmailBcc)
		}
	}
	if len(recipients) == 0 {
		return store.EmailLogEntry{}, fmt.Errorf("%w: no recipients", core.ErrInvalid)
	}
	for _, recipient := range slices.Concat(recipients, cc, bcc) {
		if !validMailbox(recipient) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: invalid recipient", core.ErrInvalid)
		}
	}
	from, err := s.senderOf(ctx, document)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	if from == "" {
		return store.EmailLogEntry{}, fmt.Errorf("%w: Sender is missing (document, website or TONKAGO_SMTP_FROM)", core.ErrInvalid)
	}
	if strings.ContainsAny(from+document.EmailSubject+document.EmailReplyTo, "\r\n") {
		return store.EmailLogEntry{}, fmt.Errorf("%w: invalid email header", core.ErrInvalid)
	}
	redirect, err := s.DebugRedirect(ctx)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	if len(redirect) > 0 {
		recipients, cc, bcc = redirect, nil, nil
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
		Cc:          cc,
		Bcc:         bcc,
		ReplyTo:     replyTo,
		Subject:     ApplyPlaceholders(document.EmailSubject, data, false),
		HTMLBody:    bodyHTML,
		Attachments: extras.attachments,
	}
	siteID, err := s.siteIDOf(ctx, document)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	profile, err := s.ResolveProfile(ctx, siteID, extras.profile, extras.access)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	return s.deliver(ctx, &document.ID, userID, message, system, mailLogDetails{params: data}, profile)
}

// SetSiteSender wires the default sender of a site (site settings).
func (s *MailService) SetSiteSender(resolve func(ctx context.Context, siteID int64) (string, error)) {
	s.siteSender = resolve
}

// SetDocumentSite wires the lookup of the site an email document belongs to.
// Documents of a nested website keep the stored site of their parent.
func (s *MailService) SetDocumentSite(resolve func(ctx context.Context, document *core.Document) (*core.Site, error)) {
	s.documentSite = resolve
}

func (s *MailService) siteIDOf(ctx context.Context, document *core.Document) (int64, error) {
	if s.documentSite == nil {
		return document.SiteID, nil
	}
	site, err := s.documentSite(ctx, document)
	if err != nil {
		return 0, fmt.Errorf("site of email %d: %w", document.ID, err)
	}
	if site == nil {
		return document.SiteID, nil
	}
	return site.ID, nil
}

// senderOf is the sender of an e-mail document: its own address, else
// the one of its site, else TONKAGO_SMTP_FROM.
func (s *MailService) senderOf(ctx context.Context, document *core.Document) (string, error) {
	if document.EmailFrom != "" {
		return document.EmailFrom, nil
	}
	siteID, err := s.siteIDOf(ctx, document)
	if err != nil {
		return "", err
	}
	if s.siteSender != nil && siteID > 0 {
		from, err := s.siteSender(ctx, siteID)
		if err != nil {
			return "", fmt.Errorf("sender of site %d: %w", siteID, err)
		}
		if from != "" {
			return from, nil
		}
	}
	return s.config.SMTPFrom, nil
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
			return nil, fmt.Errorf("%w: invalid mail debug address", core.ErrInvalid)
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
	from, err := s.senderOf(ctx, document)
	if err != nil {
		return nil, err
	}
	if !validMailbox(from) || strings.ContainsAny(document.EmailSubject, "\r\n") {
		return nil, fmt.Errorf("%w: The sender or subject of the email is invalid", core.ErrInvalid)
	}
	replyTo := parseAddresses(document.EmailReplyTo)
	for _, address := range replyTo {
		if !validMailbox(address) {
			return nil, fmt.Errorf("%w: invalid reply address", core.ErrInvalid)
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
	SiteID          int64
	Profile         string
	Access          *core.UserAccess
	DocumentID      int64
	From            string
	To              string
	ReplyTo         []string
	Subject         string
	HTML            string
	ListUnsubscribe string
	// Data are the parameters shown in the mail log.
	Data map[string]any
}

// SendRendered sends a finished mail with the system identity; debug
// redirect and mail log apply like for every other mail.
func (s *MailService) SendRendered(ctx context.Context, message RenderedMail) (store.EmailLogEntry, error) {
	if !s.Enabled() {
		return store.EmailLogEntry{}, fmt.Errorf("%w: SMTP is not configured (TONKAGO_SMTP_HOST)", core.ErrInvalid)
	}
	if strings.ContainsAny(message.Subject, "\r\n") {
		return store.EmailLogEntry{}, fmt.Errorf("%w: invalid email header", core.ErrInvalid)
	}
	for _, address := range append([]string{message.From, message.To}, message.ReplyTo...) {
		if !validMailbox(address) {
			return store.EmailLogEntry{}, fmt.Errorf("%w: invalid email address", core.ErrInvalid)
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
	profile, err := s.ResolveProfile(ctx, message.SiteID, message.Profile, message.Access)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	return s.deliver(ctx, documentID, nil, mail.Message{
		From: message.From, To: recipients, ReplyTo: message.ReplyTo,
		Subject: message.Subject, HTMLBody: message.HTML, ListUnsubscribe: message.ListUnsubscribe,
	}, true, mailLogDetails{params: message.Data}, profile)
}

func (s *MailService) deliver(ctx context.Context, documentID, userID *int64, message mail.Message, system bool, details mailLogDetails, profile string) (store.EmailLogEntry, error) {
	cfg, err := s.smtpConnection(profile)
	if err != nil {
		return store.EmailLogEntry{}, err
	}
	err = s.sender.Send(ctx, cfg, message)
	params, body, subject := mailLogContent(message, details)
	entry := store.EmailLogEntry{
		DocumentID:  documentID,
		Subject:     subject,
		Sender:      message.From,
		Recipients:  message.To,
		ReplyTo:     message.ReplyTo,
		Cc:          message.Cc,
		Bcc:         message.Bcc,
		Params:      params,
		Attachments: mailLogAttachments(message.Attachments),
		HTML:        body,
		SentBy:      userID,
		Status:      "sent",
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
		entry.Error = "Delivery failed."
		if entry.Status == "unknown" {
			entry.Error = "Delivery status unknown."
		}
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
			"recipients": len(entry.Recipients) + len(entry.Cc) + len(entry.Bcc), "status": entry.Status, "system": system})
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
			// Rows of any type end up as HTML here.
			builder.WriteString(htmlsan.Sanitize(payload.Text))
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
	editables, err := fillEditables(editables, data)
	if err != nil {
		return "", err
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
					return fmt.Errorf("%w: Email links and images need an absolute URL", core.ErrInvalid)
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
