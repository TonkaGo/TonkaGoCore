package site

import (
	"context"
	"fmt"
)

type EmailMessage struct {
	// Profile is a trusted project transport override. Empty inherits the document site.
	Profile    string
	DocumentID int64
	// DocumentPath may name the e-mail document instead of the id.
	DocumentPath string
	// Recipients replace the "to" address of the document. Without
	// recipients the mail goes to the address set in the studio.
	Recipients []string
	// Cc and Bcc replace the copies set in the document when not empty.
	// Bcc receives blind copies: envelope-only, no Bcc header.
	Cc  []string
	Bcc []string
	// ReplyTo replaces the document's reply-to address.
	ReplyTo []string
	// Data fills the template (.Data) and the {{ name }} placeholders
	// of subject and text (values are HTML-escaped; template.HTML is
	// inserted as is).
	Data map[string]any
	// Attachments are sent with the mail (max. 20 MiB together).
	Attachments []EmailAttachment
}

// EmailAttachment is one file attached to a mail.
type EmailAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

type EmailReceipt struct {
	LogID int64
}

// DeliveryUnknown indicates that a send may have succeeded. Retrying can
// create a duplicate and must be an explicit decision.
type DeliveryUnknown struct {
	Err error
}

func (e *DeliveryUnknown) Error() string {
	return fmt.Sprintf("email delivery outcome unknown: %v", e.Err)
}
func (e *DeliveryUnknown) Unwrap() error { return e.Err }

type EmailSender interface {
	Send(context.Context, EmailMessage) (EmailReceipt, error)
}
