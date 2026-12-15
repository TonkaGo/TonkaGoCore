package service

import (
	"context"
	"log/slog"
	"time"
)

// NewsletterProcessFunc performs at most one queue send attempt
// (NewsletterWorker.ProcessOne).
type NewsletterProcessFunc func(ctx context.Context) (bool, error)

// newsletterRoundCap bounds one drain round; the global send throttle
// spacing stops the loop anyway, the cap only guards pathological
// configurations.
const newsletterRoundCap = 50

// DrainNewsletterRound sends back-to-back while work remains.
func DrainNewsletterRound(ctx context.Context, process NewsletterProcessFunc) (int, error) {
	sent := 0
	for sent < newsletterRoundCap {
		processed, err := process(ctx)
		if err != nil {
			return sent, err
		}
		if !processed {
			return sent, nil
		}
		sent++
	}
	return sent, nil
}

// RunNewsletterDispatcher drains the newsletter queue in regular
// intervals until the context is cancelled. Send failures do not stop
// the dispatcher: the failed delivery is already recorded and its
// campaign paused by the worker; the next round continues with the
// remaining deliveries.
func RunNewsletterDispatcher(ctx context.Context, process NewsletterProcessFunc, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// One delivery may take up to a minute (send timeout), so a
			// round of up to the cap needs its own generous budget.
			runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			sent, err := DrainNewsletterRound(runCtx, process)
			cancel()
			if err != nil {
				slog.Warn("newsletter dispatcher round failed", "error", err, "sent", sent)
			} else if sent > 0 {
				slog.Info("newsletter deliveries sent", "count", sent)
			}
		}
	}
}
