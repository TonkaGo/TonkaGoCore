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

// NewsletterSubscriber starts a double opt-in subscription. A bundle
// supplies it (bundle.NewsletterProvider, e.g. TonkaGoNewsletter);
// without one FormContext.Newsletter is nil.
type NewsletterSubscriber interface {
	Subscribe(context.Context, NewsletterSubscription) error
}
