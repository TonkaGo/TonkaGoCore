package service

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/site"
)

type pageNewsletterSubscriber struct {
	consents *NewsletterConsentService
	mails    *MailService
	site     core.Site
	secure   bool
}

// NewPageNewsletterSubscriber scopes subscriptions to the resolved site.
func NewPageNewsletterSubscriber(consents *NewsletterConsentService, mails *MailService, currentSite *core.Site, secure bool) site.NewsletterSubscriber {
	if currentSite == nil {
		return pageNewsletterSubscriber{consents: consents, mails: mails, secure: secure}
	}
	return pageNewsletterSubscriber{consents: consents, mails: mails, site: *currentSite, secure: secure}
}

func (s pageNewsletterSubscriber) Subscribe(ctx context.Context, input site.NewsletterSubscription) error {
	if s.consents == nil || s.mails == nil || s.mails.documents == nil || s.site.ID < 1 {
		return fmt.Errorf("newsletter subscription is unavailable")
	}
	email, err := newsletterAddress(input.Email)
	if err != nil {
		return err
	}
	if len(s.site.Domains) == 0 || s.site.Domains[0] == "" {
		return fmt.Errorf("%w: newsletter site needs a main domain", core.ErrInvalid)
	}
	if input.ConfirmationDocumentID < 1 {
		return fmt.Errorf("%w: confirmation email document is required", core.ErrInvalid)
	}
	if !s.mails.Enabled() {
		return fmt.Errorf("%w: SMTP is not configured", core.ErrInvalid)
	}
	if recipients, err := s.mails.DebugRedirect(ctx); err != nil {
		return err
	} else if len(recipients) > 0 {
		// The opt-in may only proceed when the redirect targets exactly
		// the subscribing address (test environments must not receive
		// real consents).
		if len(recipients) != 1 || recipients[0] != email {
			return fmt.Errorf("%w: debug recipient must match the subscribing address", core.ErrInvalid)
		}
	}
	document, err := s.mails.documents.Get(ctx, core.UserAccess{IsAdmin: true}, input.ConfirmationDocumentID)
	if err != nil {
		return fmt.Errorf("load confirmation email: %w", err)
	}
	if document == nil || document.SiteID != s.site.ID || document.Type != core.DocumentTypeEmail || !document.Published {
		return fmt.Errorf("%w: confirmation email must be published on this site", core.ErrInvalid)
	}
	token, created, err := s.consents.Request(ctx, s.site.ID, email, input.ConsentText)
	if err != nil || !created {
		return err
	}
	scheme := "http"
	if s.secure {
		scheme = "https"
	}
	host := s.site.Domains[0]
	if ip := net.ParseIP(host); ip != nil && strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	link := url.URL{Scheme: scheme, Host: host, Path: "/_tonkago/newsletter/confirm"}
	query := link.Query()
	query.Set("token", token)
	link.RawQuery = query.Encode()
	data := make(map[string]any, len(input.Data)+1)
	for key, value := range input.Data {
		data[key] = value
	}
	data["ConfirmationURL"] = link.String()
	_, err = NewPageEmailSender(s.mails).Send(ctx, site.EmailMessage{DocumentID: input.ConfirmationDocumentID, Recipients: []string{email}, Data: data})
	if err != nil {
		return fmt.Errorf("send newsletter confirmation: %w", err)
	}
	return nil
}
