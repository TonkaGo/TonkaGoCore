package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/site"
)

type pageEmailSender struct {
	mails *MailService
}

func NewPageEmailSender(mails *MailService) site.EmailSender {
	if mails == nil {
		return nil
	}
	return pageEmailSender{mails: mails}
}

func (s pageEmailSender) Send(ctx context.Context, message site.EmailMessage) (site.EmailReceipt, error) {
	entry, err := s.mails.SendSystemDocument(ctx, message.DocumentID, message.Recipients, message.Bcc, message.Data)
	if err != nil {
		var unknown *mail.DeliveryUnknown
		if errors.As(err, &unknown) {
			return site.EmailReceipt{}, &site.DeliveryUnknown{Err: err}
		}
		return site.EmailReceipt{}, fmt.Errorf("send form email: %w", err)
	}
	return site.EmailReceipt{LogID: entry.ID}, nil
}
