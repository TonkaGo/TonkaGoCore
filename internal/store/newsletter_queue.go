package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/store/sqlc"
)

type NewsletterSnapshot struct {
	ConsentID              int64
	ObjectID               int64
	Recipient              string
	Sender                 string
	ReplyTo                []string
	Subject                string
	HTMLBody               string
	UnsubscribePlaceholder string
}

type NewsletterDelivery struct {
	ID                     int64
	Campaign               int64
	SiteID                 int64
	DocumentID             *int64
	ConsentID              int64
	ObjectID               *int64
	Recipient              string
	Sender                 string
	ReplyTo                []string
	Subject                string
	HTMLBody               string
	UnsubscribePlaceholder string
	Token                  []byte
}

type NewsletterQueue struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewNewsletterQueue(pool *pgxpool.Pool, queries *sqlc.Queries) *NewsletterQueue {
	return &NewsletterQueue{pool: pool, queries: queries}
}

// Create atomically snapshots every recipient and starts the campaign.
func (q *NewsletterQueue) Create(ctx context.Context, siteID, documentID int64, userID *int64, snapshots []NewsletterSnapshot) (int64, error) {
	if siteID < 1 || documentID < 1 || len(snapshots) == 0 {
		return 0, fmt.Errorf("invalid newsletter campaign")
	}
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin newsletter campaign: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := q.queries.WithTx(tx)
	campaign, err := queries.CreateNewsletterCampaign(ctx, sqlc.CreateNewsletterCampaignParams{
		SiteID: siteID, DocumentID: documentID, CreatedBy: userID,
	})
	if err != nil {
		return 0, fmt.Errorf("create newsletter campaign: %w", err)
	}
	for _, snapshot := range snapshots {
		if snapshot.ConsentID < 1 || snapshot.ObjectID < 1 || snapshot.Recipient == "" || snapshot.Sender == "" ||
			!core.HasNewsletterUnsubscribeLink(snapshot.HTMLBody, snapshot.UnsubscribePlaceholder) {
			return 0, fmt.Errorf("invalid newsletter snapshot")
		}
		replyTo := snapshot.ReplyTo
		if replyTo == nil {
			replyTo = []string{}
		}
		_, err = queries.AddNewsletterDelivery(ctx, sqlc.AddNewsletterDeliveryParams{
			CampaignID: campaign.ID, ConsentID: snapshot.ConsentID, ObjectID: &snapshot.ObjectID,
			Recipient: snapshot.Recipient, Sender: snapshot.Sender, ReplyTo: replyTo, Subject: snapshot.Subject, HtmlBody: snapshot.HTMLBody,
			UnsubscribePlaceholder: snapshot.UnsubscribePlaceholder,
		})
		if err != nil {
			return 0, fmt.Errorf("add newsletter snapshot: %w", err)
		}
	}
	started, err := queries.StartNewsletterCampaign(ctx, campaign.ID)
	if err != nil || started != 1 {
		if err == nil {
			err = errors.New("campaign could not be started")
		}
		return 0, fmt.Errorf("start newsletter campaign: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit newsletter campaign: %w", err)
	}
	return campaign.ID, nil
}

// Claim reserves one globally throttled attempt; unfinished attempts are never
// automatically retried after their lease expires.
func (q *NewsletterQueue) Claim(ctx context.Context, hourlyLimit, leaseSeconds int32) (*NewsletterDelivery, error) {
	if hourlyLimit < 1 || hourlyLimit > 3_600_000 || leaseSeconds < 1 {
		return nil, fmt.Errorf("invalid newsletter queue limits")
	}
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return nil, fmt.Errorf("create newsletter attempt token: %w", err)
	}
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin newsletter claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := q.queries.WithTx(tx)
	if _, err := queries.LockNewsletterThrottle(ctx); err != nil {
		return nil, fmt.Errorf("lock newsletter throttle: %w", err)
	}
	next, err := queries.NextNewsletterDelivery(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("select newsletter delivery: %w", err)
	}
	campaign, err := queries.LockRunningNewsletterCampaign(ctx, next.CampaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("lock newsletter campaign: %w", err)
	}
	if _, err := queries.ReserveNewsletterSendSlot(ctx, float64(hourlyLimit)); errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("reserve newsletter send slot: %w", err)
	}
	row, err := queries.ClaimNewsletterDelivery(ctx, sqlc.ClaimNewsletterDeliveryParams{ID: next.ID, Token: token, LeaseSeconds: leaseSeconds})
	if err != nil {
		return nil, fmt.Errorf("claim newsletter delivery: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit newsletter claim: %w", err)
	}
	return &NewsletterDelivery{
		ID: row.ID, Campaign: row.CampaignID, SiteID: campaign.SiteID, DocumentID: campaign.DocumentID,
		ConsentID: row.ConsentID, ObjectID: row.ObjectID,
		Recipient: row.Recipient, Sender: row.Sender, ReplyTo: row.ReplyTo, Subject: row.Subject, HTMLBody: row.HtmlBody,
		UnsubscribePlaceholder: row.UnsubscribePlaceholder, Token: token,
	}, nil
}

func (q *NewsletterQueue) PrepareUnsubscribe(ctx context.Context, id int64, token, digest []byte) (bool, error) {
	if id < 1 || len(token) != 32 || len(digest) != 32 {
		return false, fmt.Errorf("invalid newsletter attempt")
	}
	count, err := q.queries.PrepareNewsletterUnsubscribe(ctx, sqlc.PrepareNewsletterUnsubscribeParams{ID: id, Token: token, Digest: digest})
	if err != nil {
		return false, fmt.Errorf("check newsletter eligibility: %w", err)
	}
	return count == 1, nil
}

func (q *NewsletterQueue) Finish(ctx context.Context, id int64, token []byte, status string, logID *int64, message string) error {
	if id < 1 || len(token) != 32 || (status != "sent" && status != "failed" && status != "unknown" && status != "skipped") {
		return fmt.Errorf("invalid newsletter delivery result")
	}
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin newsletter completion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := q.queries.WithTx(tx)
	row, err := queries.LockNewsletterDeliveryAttempt(ctx, sqlc.LockNewsletterDeliveryAttemptParams{ID: id, Token: token})
	if err != nil {
		return fmt.Errorf("lock newsletter attempt: %w", err)
	}
	if _, err := queries.LockNewsletterCampaign(ctx, row.CampaignID); err != nil {
		return fmt.Errorf("lock newsletter campaign: %w", err)
	}
	_, err = queries.FinishNewsletterDelivery(ctx, sqlc.FinishNewsletterDeliveryParams{
		ID: id, Token: token, Status: status, EmailLogID: logID, Error: message,
	})
	if err != nil {
		return fmt.Errorf("finish newsletter delivery: %w", err)
	}
	if status == "failed" || status == "unknown" {
		if _, err := queries.PauseNewsletterCampaign(ctx, sqlc.PauseNewsletterCampaignParams{ID: row.CampaignID, Reason: status}); err != nil {
			return fmt.Errorf("pause newsletter campaign: %w", err)
		}
	} else if _, err := queries.CompleteNewsletterCampaign(ctx, row.CampaignID); err != nil {
		return fmt.Errorf("complete newsletter campaign: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit newsletter completion: %w", err)
	}
	return nil
}

func (q *NewsletterQueue) Expire(ctx context.Context) (int, error) {
	rows, err := q.queries.ExpireNewsletterDeliveries(ctx)
	if err != nil {
		return 0, fmt.Errorf("expire newsletter attempts: %w", err)
	}
	return len(rows), nil
}

func (q *NewsletterQueue) Resume(ctx context.Context, campaignID int64) (bool, error) {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin newsletter resume: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := q.queries.WithTx(tx)
	count, err := queries.ResumeNewsletterCampaign(ctx, campaignID)
	if err != nil {
		return false, fmt.Errorf("resume newsletter campaign: %w", err)
	}
	if count != 1 {
		return false, nil
	}
	if _, err := queries.CompleteNewsletterCampaign(ctx, campaignID); err != nil {
		return false, fmt.Errorf("complete newsletter campaign: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit newsletter resume: %w", err)
	}
	return true, nil
}

// Retry is an explicit action; callers must warn that an unknown result may
// already have been delivered.
func (q *NewsletterQueue) Retry(ctx context.Context, deliveryID int64) (bool, error) {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin newsletter retry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := q.queries.WithTx(tx)
	delivery, err := queries.LockNewsletterDelivery(ctx, deliveryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("lock newsletter delivery: %w", err)
	}
	if _, err := queries.LockNewsletterCampaign(ctx, delivery.CampaignID); err != nil {
		return false, fmt.Errorf("lock newsletter campaign: %w", err)
	}
	count, err := queries.RetryNewsletterDelivery(ctx, deliveryID)
	if err != nil {
		return false, fmt.Errorf("retry newsletter delivery: %w", err)
	}
	if count != 1 {
		return false, nil
	}
	if _, err := queries.ReopenCompletedNewsletterCampaign(ctx, delivery.CampaignID); err != nil {
		return false, fmt.Errorf("reopen newsletter campaign: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit newsletter retry: %w", err)
	}
	return true, nil
}
