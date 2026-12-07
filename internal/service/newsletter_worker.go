package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/mail"
	"github.com/tonkago/tonkago/internal/store"
)

type NewsletterQueueStore interface {
	Claim(context.Context, int32, int32) (*store.NewsletterDelivery, error)
	PrepareUnsubscribe(context.Context, int64, []byte, []byte) (bool, error)
	Finish(context.Context, int64, []byte, string, *int64, string) error
	Expire(context.Context) (int, error)
}

type NewsletterWorker struct {
	queue NewsletterQueueStore
	mails *MailService
}

func NewNewsletterWorker(queue NewsletterQueueStore, mails *MailService) *NewsletterWorker {
	return &NewsletterWorker{queue: queue, mails: mails}
}

// ProcessOne sends at most one snapshot. A claim survives process failure and
// is subsequently marked unknown rather than being sent again automatically.
func (w *NewsletterWorker) ProcessOne(ctx context.Context, hourlyLimit int32) (bool, error) {
	if w.queue == nil || w.mails == nil {
		return false, fmt.Errorf("newsletter worker unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if _, err := w.queue.Expire(ctx); err != nil {
		return false, fmt.Errorf("recover interrupted newsletter attempts: %w", err)
	}
	delivery, err := w.queue.Claim(ctx, hourlyLimit, 120)
	if err != nil {
		return false, fmt.Errorf("claim newsletter delivery: %w", err)
	}
	if delivery == nil {
		return false, nil
	}
	if !core.HasNewsletterUnsubscribeLink(delivery.HTMLBody, delivery.UnsubscribePlaceholder) {
		err := fmt.Errorf("invalid newsletter unsubscribe placeholder")
		finishErr := w.queue.Finish(ctx, delivery.ID, delivery.Token, "failed", nil, err.Error())
		return true, errors.Join(err, finishErr)
	}
	unsubscribe, digest, err := newNewsletterToken()
	if err != nil {
		finishErr := w.queue.Finish(ctx, delivery.ID, delivery.Token, "failed", nil, "unsubscribe token creation failed")
		return true, errors.Join(err, finishErr)
	}
	eligible, err := w.queue.PrepareUnsubscribe(ctx, delivery.ID, delivery.Token, digest)
	if err != nil {
		finishErr := w.queue.Finish(ctx, delivery.ID, delivery.Token, "failed", nil, "consent verification failed")
		return true, errors.Join(fmt.Errorf("verify newsletter consent: %w", err), finishErr)
	}
	if !eligible {
		if err := w.queue.Finish(ctx, delivery.ID, delivery.Token, "skipped", nil, "consent or object no longer available"); err != nil {
			return true, fmt.Errorf("skip newsletter delivery: %w", err)
		}
		return true, nil
	}
	delivery.HTMLBody = strings.ReplaceAll(delivery.HTMLBody, delivery.UnsubscribePlaceholder, unsubscribe)
	entry, sendErr := w.mails.sendNewsletterSnapshot(ctx, *delivery)
	status := "sent"
	message := ""
	var logID *int64
	if entry.ID > 0 {
		logID = &entry.ID
	}
	if sendErr != nil {
		status = "failed"
		var unknown *mail.DeliveryUnknown
		if errors.As(sendErr, &unknown) {
			status = "unknown"
		}
		message = sendErr.Error()
	}
	if err := w.queue.Finish(ctx, delivery.ID, delivery.Token, status, logID, message); err != nil {
		return true, errors.Join(sendErr, fmt.Errorf("finish newsletter delivery: %w", err))
	}
	if sendErr != nil {
		return true, fmt.Errorf("send newsletter snapshot: %w", sendErr)
	}
	return true, nil
}
