package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/mail"
	"github.com/TonkaGo/TonkaGoCore/site"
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
	attachments := make([]mail.Attachment, 0, len(message.Attachments))
	for _, attachment := range message.Attachments {
		attachments = append(attachments, mail.Attachment{Filename: attachment.Filename, ContentType: attachment.ContentType, Data: attachment.Data})
	}
	entry, err := s.mails.SendSystemMail(ctx, SystemMail{Profile: message.Profile,
		DocumentID: message.DocumentID, DocumentPath: message.DocumentPath,
		Recipients: message.Recipients, Cc: message.Cc, Bcc: message.Bcc, ReplyTo: message.ReplyTo,
		Data: message.Data, Attachments: attachments,
	})
	if err != nil {
		var unknown *mail.DeliveryUnknown
		if errors.As(err, &unknown) {
			return site.EmailReceipt{}, &site.DeliveryUnknown{Err: err}
		}
		return site.EmailReceipt{}, fmt.Errorf("send email: %w", err)
	}
	return site.EmailReceipt{LogID: entry.ID}, nil
}
