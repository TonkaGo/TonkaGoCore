package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/html"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store"
)

type newsletterCampaignQueue interface {
	Create(context.Context, int64, int64, *int64, []store.NewsletterSnapshot) (int64, error)
}

type newsletterSiteLookup interface {
	GetSite(context.Context, int64) (*core.Site, error)
}

type NewsletterCampaignService struct {
	selector *NewsletterRecipientSelector
	mails    *MailService
	sites    newsletterSiteLookup
	queue    newsletterCampaignQueue
	objects  *ObjectService
}

func NewNewsletterCampaignService(selector *NewsletterRecipientSelector, mails *MailService, sites newsletterSiteLookup, queue newsletterCampaignQueue) *NewsletterCampaignService {
	return &NewsletterCampaignService{selector: selector, mails: mails, sites: sites, queue: queue}
}

// SetObjects enables campaign mirror objects (newsletter_campaign
// class); nil keeps mirroring disabled.
func (s *NewsletterCampaignService) SetObjects(objects *ObjectService) {
	s.objects = objects
}

// Start renders every selected recipient before atomically starting the queue.
// The fingerprint must come from the preview shown to the user.
func (s *NewsletterCampaignService) Start(ctx context.Context, access core.UserAccess, filter NewsletterRecipientFilter, expectedFingerprint string) (int64, NewsletterRecipientPreview, error) {
	var preview NewsletterRecipientPreview
	if s.selector == nil || s.mails == nil || s.mails.documents == nil || s.sites == nil || s.queue == nil {
		return 0, preview, fmt.Errorf("newsletter campaigns unavailable")
	}
	if access.UserID < 1 {
		return 0, preview, core.ErrForbidden
	}
	preview, err := s.selector.Preview(ctx, access, filter)
	if err != nil {
		return 0, preview, err
	}
	fingerprint, err := preview.Fingerprint()
	if err != nil {
		return 0, preview, err
	}
	if expectedFingerprint == "" || expectedFingerprint != fingerprint {
		return 0, preview, fmt.Errorf("%w: newsletter audience changed; review it again", core.ErrConflict)
	}
	if len(preview.Recipients) == 0 {
		return 0, preview, fmt.Errorf("%w: no eligible newsletter recipients", core.ErrInvalid)
	}
	if !s.mails.Enabled() {
		return 0, preview, fmt.Errorf("%w: SMTP is not configured", core.ErrInvalid)
	}
	document, err := s.mails.documents.Get(ctx, access, filter.DocumentID)
	if err != nil {
		return 0, preview, fmt.Errorf("load newsletter document: %w", err)
	}
	if document == nil || document.SiteID != preview.SiteID || document.Type != core.DocumentTypeEmail || !document.Published {
		return 0, preview, fmt.Errorf("%w: newsletter document changed", core.ErrInvalid)
	}
	for _, right := range []core.PathRight{core.RightView, core.RightPublish} {
		if err := requireRight(access, core.ElementDocument, document.Path, right); err != nil {
			return 0, preview, err
		}
	}
	site, err := s.sites.GetSite(ctx, preview.SiteID)
	if err != nil {
		return 0, preview, fmt.Errorf("load newsletter site: %w", err)
	}
	if site == nil || len(site.Domains) == 0 || site.Domains[0] == "" {
		return 0, preview, fmt.Errorf("%w: newsletter site needs a main domain", core.ErrInvalid)
	}
	host := site.Domains[0]
	scheme := "https"
	if host == "localhost" || net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback() {
		scheme = "http"
	}
	if ip := net.ParseIP(host); ip != nil && strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	baseURL, err := url.Parse(scheme + "://" + host + "/_tonkago/newsletter/unsubscribe")
	if err != nil || baseURL.Host != host || baseURL.Hostname() == "" || baseURL.User != nil ||
		baseURL.Path != "/_tonkago/newsletter/unsubscribe" || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return 0, preview, fmt.Errorf("%w: invalid newsletter site domain", core.ErrInvalid)
	}
	from := document.EmailFrom
	if from == "" {
		from = s.mails.config.SMTPFrom
	}
	if !validMailbox(from) || strings.ContainsAny(document.EmailSubject, "\r\n") {
		return 0, preview, fmt.Errorf("%w: invalid newsletter sender or subject", core.ErrInvalid)
	}
	var replyTo []string
	if document.EmailReplyTo != "" {
		for _, address := range strings.Split(document.EmailReplyTo, ",") {
			address = strings.TrimSpace(address)
			if !validMailbox(address) {
				return 0, preview, fmt.Errorf("%w: invalid newsletter reply-to", core.ErrInvalid)
			}
			replyTo = append(replyTo, address)
		}
	}
	editables, err := s.mails.documents.EmailBody(ctx, document)
	if err != nil {
		return 0, preview, fmt.Errorf("load newsletter editables: %w", err)
	}
	snapshots := make([]store.NewsletterSnapshot, 0, len(preview.Recipients))
	for _, recipient := range preview.Recipients {
		var objectData map[string]any
		decoder := json.NewDecoder(bytes.NewReader(recipient.Object.Data))
		decoder.UseNumber()
		if err := decoder.Decode(&objectData); err != nil || objectData == nil {
			return 0, preview, fmt.Errorf("%w: invalid newsletter object %d", core.ErrInvalid, recipient.Object.ID)
		}
		placeholder, _, err := newNewsletterToken()
		if err != nil {
			return 0, preview, err
		}
		unsubscribeURL := *baseURL
		unsubscribeURL.RawQuery = url.Values{"token": {placeholder}}.Encode()
		body, err := s.mails.renderBodyWithEditables(ctx, document, editables, map[string]any{
			"Object": objectData, "Email": recipient.Email, "UnsubscribeURL": unsubscribeURL.String(),
		})
		if err != nil {
			return 0, preview, fmt.Errorf("render newsletter recipient %d: %w", recipient.Object.ID, err)
		}
		if !validNewsletterSnapshotLink(body, placeholder, &unsubscribeURL) {
			return 0, preview, fmt.Errorf("%w: newsletter requires one site unsubscribe link", core.ErrInvalid)
		}
		snapshots = append(snapshots, store.NewsletterSnapshot{
			ConsentID: recipient.ConsentID, ObjectID: recipient.Object.ID, Recipient: recipient.Email,
			Sender: from, ReplyTo: replyTo, Subject: document.EmailSubject, HTMLBody: body,
			UnsubscribePlaceholder: placeholder,
		})
	}
	campaign, err := s.queue.Create(ctx, preview.SiteID, document.ID, &access.UserID, snapshots)
	if err != nil {
		return 0, preview, fmt.Errorf("start newsletter campaign: %w", err)
	}
	mirrorCampaignCreate(ctx, s.objects, campaign, document, from, snapshots)
	return campaign, preview, nil
}

func validNewsletterSnapshotLink(body, placeholder string, expected *url.URL) bool {
	if strings.Count(body, placeholder) != 1 || !core.HasNewsletterUnsubscribeLink(body, placeholder) {
		return false
	}
	tokenizer := html.NewTokenizer(strings.NewReader(body))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return false
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if token.Data != "a" {
				continue
			}
			for _, attr := range token.Attr {
				if attr.Key != "href" {
					continue
				}
				target, err := url.Parse(attr.Val)
				if err == nil && target.Scheme == expected.Scheme && target.Host == expected.Host &&
					target.Path == expected.Path && target.Query().Get("token") == placeholder {
					return true
				}
			}
		}
	}
}
