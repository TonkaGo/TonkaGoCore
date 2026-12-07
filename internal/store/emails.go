package store

// Email log persistence (editor-style mail sending history).

import (
	"context"
	"time"

	"github.com/tonkago/tonkago/internal/store/sqlc"
)

// EmailLogEntry is one send attempt.
type EmailLogEntry struct {
	ID         int64     `json:"id"`
	DocumentID *int64    `json:"document_id"`
	Subject    string    `json:"subject"`
	Recipients []string  `json:"recipients"`
	Status     string    `json:"status"` // sent | error | unknown
	Error      string    `json:"error,omitempty"`
	SentBy     *int64    `json:"sent_by,omitempty"`
	ActorKind  *string   `json:"actor_kind,omitempty"`
	SentAt     time.Time `json:"sent_at"`
}

// EmailLogs provides the email log persistence.
type EmailLogs struct {
	queries *sqlc.Queries
}

func NewEmailLogs(queries *sqlc.Queries) *EmailLogs {
	return &EmailLogs{queries: queries}
}

// Insert stores one send attempt.
func (r *EmailLogs) Insert(ctx context.Context, entry EmailLogEntry) (EmailLogEntry, error) {
	var message *string
	if entry.Error != "" {
		message = &entry.Error
	}
	row, err := r.queries.InsertEmailLog(ctx, sqlc.InsertEmailLogParams{
		DocumentID: entry.DocumentID,
		Subject:    entry.Subject,
		Recipients: entry.Recipients,
		Status:     entry.Status,
		Error:      message,
		SentBy:     entry.SentBy,
		ActorKind:  entry.ActorKind,
	})
	if err != nil {
		return EmailLogEntry{}, mapError(err)
	}
	return mapEmailLog(row), nil
}

// List returns the newest 100 entries.
func (r *EmailLogs) List(ctx context.Context) ([]EmailLogEntry, error) {
	rows, err := r.queries.ListEmailLog(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	entries := make([]EmailLogEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, mapEmailLog(row))
	}
	return entries, nil
}

func mapEmailLog(row sqlc.EmailLog) EmailLogEntry {
	entry := EmailLogEntry{
		ID:         row.ID,
		DocumentID: row.DocumentID,
		Subject:    row.Subject,
		Recipients: row.Recipients,
		Status:     row.Status,
		SentBy:     row.SentBy,
		ActorKind:  row.ActorKind,
		SentAt:     row.SentAt.Time,
	}
	if row.Error != nil {
		entry.Error = *row.Error
	}
	return entry
}
