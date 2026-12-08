package site

import (
	"context"
	"fmt"
)

type EmailMessage struct {
	DocumentID int64
	Recipients []string
	// Bcc receives blind copies: envelope-only, no Bcc header.
	Bcc  []string
	Data map[string]any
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
