package store

// Email log persistence (editor-style mail sending history).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// EmailLogEntry is one send attempt.
type EmailLogEntry struct {
	ID         int64     `json:"id"`
	DocumentID *int64    `json:"document_id"`
	Subject    string    `json:"subject"`
	Sender     string    `json:"sender"`
	Recipients []string  `json:"recipients"`
	ReplyTo    []string  `json:"reply_to"`
	Cc         []string  `json:"cc"`
	Bcc        []string  `json:"bcc"`
	Status     string    `json:"status"` // sent | error | unknown
	Error      string    `json:"error,omitempty"`
	SentBy     *int64    `json:"sent_by,omitempty"`
	ActorKind  *string   `json:"actor_kind,omitempty"`
	SentAt     time.Time `json:"sent_at"`
	// HasContent reports a stored HTML body (lists leave HTML, Params and
	// Attachments empty).
	HasContent  bool                 `json:"has_content"`
	Params      json.RawMessage      `json:"params,omitempty"`
	Attachments []EmailLogAttachment `json:"attachments,omitempty"`
	HTML        string               `json:"-"`
}

// EmailLogAttachment describes an attachment; its data is not logged.
type EmailLogAttachment struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
}

// EmailLogFilter selects one page of the log.
type EmailLogFilter struct {
	// Search matches subject, sender and recipients.
	Search string
	// Before returns entries older than this id (0 = newest).
	Before int64
	Limit  int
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
	params := entry.Params
	if len(params) == 0 {
		params = json.RawMessage(`{}`)
	}
	attachments, err := json.Marshal(append([]EmailLogAttachment{}, entry.Attachments...))
	if err != nil {
		return EmailLogEntry{}, fmt.Errorf("encode mail attachments: %w", err)
	}
	row, err := r.queries.InsertEmailLog(ctx, sqlc.InsertEmailLogParams{
		DocumentID:  entry.DocumentID,
		Subject:     entry.Subject,
		Recipients:  textArray(entry.Recipients),
		Status:      entry.Status,
		Error:       message,
		SentBy:      entry.SentBy,
		ActorKind:   entry.ActorKind,
		Sender:      entry.Sender,
		ReplyTo:     textArray(entry.ReplyTo),
		Cc:          textArray(entry.Cc),
		Bcc:         textArray(entry.Bcc),
		Params:      params,
		Attachments: attachments,
		Html:        entry.HTML,
	})
	if err != nil {
		return EmailLogEntry{}, mapError(err)
	}
	entry.ID, entry.SentAt, entry.HasContent = row.ID, row.SentAt.Time, entry.HTML != ""
	return entry, nil
}

// textArray keeps NOT NULL array columns from receiving NULL.
func textArray(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// List returns one page without content, newest first, and the number of
// entries that match the search.
func (r *EmailLogs) List(ctx context.Context, filter EmailLogFilter) ([]EmailLogEntry, int64, error) {
	search := ""
	if text := strings.TrimSpace(filter.Search); text != "" {
		search = "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
	}
	total, err := r.queries.CountEmailLog(ctx, search)
	if err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := r.queries.ListEmailLog(ctx, sqlc.ListEmailLogParams{Before: filter.Before, Search: search, RowLimit: int32(filter.Limit)})
	if err != nil {
		return nil, 0, mapError(err)
	}
	entries := make([]EmailLogEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, EmailLogEntry{
			ID: row.ID, DocumentID: row.DocumentID, Subject: row.Subject, Sender: row.Sender,
			Recipients: row.Recipients, ReplyTo: row.ReplyTo, Cc: row.Cc, Bcc: row.Bcc,
			Status: row.Status, Error: derefString(row.Error), SentBy: row.SentBy, ActorKind: row.ActorKind,
			SentAt: row.SentAt.Time, HasContent: row.HasContent,
		})
	}
	return entries, total, nil
}

// Get returns one entry with its content (nil when unknown).
func (r *EmailLogs) Get(ctx context.Context, id int64) (*EmailLogEntry, error) {
	row, err := r.queries.GetEmailLog(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapError(err)
	}
	entry := EmailLogEntry{
		ID: row.ID, DocumentID: row.DocumentID, Subject: row.Subject, Sender: row.Sender,
		Recipients: row.Recipients, ReplyTo: row.ReplyTo, Cc: row.Cc, Bcc: row.Bcc,
		Status: row.Status, Error: derefString(row.Error), SentBy: row.SentBy, ActorKind: row.ActorKind,
		SentAt: row.SentAt.Time, HasContent: row.Html != "", Params: row.Params, HTML: row.Html,
	}
	if err := json.Unmarshal(row.Attachments, &entry.Attachments); err != nil {
		return nil, fmt.Errorf("decode mail attachments: %w", err)
	}
	return &entry, nil
}

// DeleteOld removes entries beyond the newest keep that are older than
// olderThan.
func (r *EmailLogs) DeleteOld(ctx context.Context, keep int64, olderThan time.Time) (int64, error) {
	count, err := r.queries.DeleteOldEmailLog(ctx, sqlc.DeleteOldEmailLogParams{
		Keep: keep, OlderThan: pgtype.Timestamptz{Time: olderThan, Valid: true},
	})
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}
