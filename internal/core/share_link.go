package core

import "time"

// ShareLink opens a page preview or a file without an account until it
// expires. Exactly one of DocumentID and AssetID is set.
type ShareLink struct {
	ID            int64
	TokenHash     string
	DocumentID    *int64
	AssetID       *int64
	Label         string
	PasswordHash  string
	CreatedBy     int64
	CreatedByName string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	Uses          int64
	LastUsedAt    *time.Time
}
