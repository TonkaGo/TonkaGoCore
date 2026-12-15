package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tonkago/tonkago/internal/store/sqlc"
)

type NewsletterAttemptInfo struct {
	ID          int64      `json:"id"`
	Status      string     `json:"status"`
	EmailLogID  *int64     `json:"email_log_id"`
	Error       string     `json:"error"`
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

type NewsletterDeliveryInfo struct {
	ID        int64                   `json:"id"`
	ObjectID  *int64                  `json:"object_id"`
	Recipient string                  `json:"recipient"`
	Status    string                  `json:"status"`
	Attempts  []NewsletterAttemptInfo `json:"attempts"`
	Path      *string                 `json:"-"`
	ClassKey  *string                 `json:"-"`
	ClassName *string                 `json:"-"`
}

type NewsletterCampaignInfo struct {
	ID             int64                    `json:"id"`
	SiteID         int64                    `json:"site_id"`
	DocumentID     *int64                   `json:"document_id"`
	CreatedBy      *int64                   `json:"created_by"`
	Status         string                   `json:"status"`
	PauseReason    string                   `json:"pause_reason"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
	MirrorObjectID *int64                   `json:"mirror_object_id,omitempty"`
	Deliveries     []NewsletterDeliveryInfo `json:"deliveries"`
}

func (q *NewsletterQueue) CampaignIDs(ctx context.Context, documentID int64) ([]int64, error) {
	rows, err := q.queries.ListNewsletterCampaignsForDocument(ctx, &documentID)
	if err != nil {
		return nil, fmt.Errorf("list newsletter campaigns: %w", err)
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids, nil
}

// Campaign reads the campaign, delivery access metadata and attempt history
// from one consistent snapshot; the caller must authorize before returning it.
func (q *NewsletterQueue) Campaign(ctx context.Context, id int64) (*NewsletterCampaignInfo, error) {
	return q.campaign(ctx, id, true)
}

// CampaignSummary is Campaign without the attempt history (list views
// do not need per-delivery attempts; the detail read loads them).
func (q *NewsletterQueue) CampaignSummary(ctx context.Context, id int64) (*NewsletterCampaignInfo, error) {
	return q.campaign(ctx, id, false)
}

func (q *NewsletterQueue) campaign(ctx context.Context, id int64, includeAttempts bool) (*NewsletterCampaignInfo, error) {
	tx, err := q.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin newsletter status: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := q.queries.WithTx(tx)
	row, err := queries.GetNewsletterCampaign(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get newsletter campaign: %w", err)
	}
	deliveries, err := queries.ListNewsletterDeliveryDetails(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list newsletter deliveries: %w", err)
	}
	var attempts []sqlc.ListNewsletterCampaignAttemptsRow
	if includeAttempts {
		attempts, err = queries.ListNewsletterCampaignAttempts(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("list newsletter attempts: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("finish newsletter status: %w", err)
	}
	result := &NewsletterCampaignInfo{
		ID: row.ID, SiteID: row.SiteID, DocumentID: row.DocumentID, CreatedBy: row.CreatedBy,
		Status: row.Status, PauseReason: row.PauseReason, CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
		Deliveries: make([]NewsletterDeliveryInfo, 0, len(deliveries)),
	}
	byDelivery := make(map[int64][]NewsletterAttemptInfo, len(deliveries))
	for _, attempt := range attempts {
		info := NewsletterAttemptInfo{ID: attempt.ID, Status: attempt.Status, EmailLogID: attempt.EmailLogID, Error: attempt.Error, StartedAt: attempt.StartedAt.Time}
		if attempt.CompletedAt.Valid {
			completed := attempt.CompletedAt.Time
			info.CompletedAt = &completed
		}
		byDelivery[attempt.DeliveryID] = append(byDelivery[attempt.DeliveryID], info)
	}
	for _, delivery := range deliveries {
		history := byDelivery[delivery.ID]
		if history == nil {
			history = []NewsletterAttemptInfo{}
		}
		result.Deliveries = append(result.Deliveries, NewsletterDeliveryInfo{
			ID: delivery.ID, ObjectID: delivery.ObjectID, Recipient: delivery.Recipient, Status: delivery.Status,
			Path: delivery.ObjectPath, ClassKey: delivery.ClassKey, ClassName: delivery.ClassName, Attempts: history,
		})
	}
	return result, nil
}

func (q *NewsletterQueue) Pause(ctx context.Context, id int64) (bool, error) {
	count, err := q.queries.PauseNewsletterCampaign(ctx, sqlc.PauseNewsletterCampaignParams{ID: id, Reason: "manual"})
	if err != nil {
		return false, fmt.Errorf("pause newsletter campaign: %w", err)
	}
	return count == 1, nil
}
