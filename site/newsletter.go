package site

import "context"

// NewsletterSubscription must be submitted only after the visitor explicitly
// accepts the exact consent text shown in the form.
type NewsletterSubscription struct {
	Email                  string
	ConsentText            string
	ConfirmationDocumentID int64
	Data                   map[string]any
}

type NewsletterSubscriber interface {
	Subscribe(context.Context, NewsletterSubscription) error
}
