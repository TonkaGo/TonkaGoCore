package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
)

const (
	// licenseLeadDays is how early the end of a licence is announced.
	licenseLeadDays = 30
	maxNoticeLines  = 10
)

// licenseRange turns a licence filter into its first and last end date.
func licenseRange(state string, now time.Time) (from, to string, ok bool) {
	switch state {
	case "":
		return "", "", true
	case "expired":
		return "0001-01-01", now.AddDate(0, 0, -1).Format(time.DateOnly), true
	case "soon":
		return now.Format(time.DateOnly), now.AddDate(0, 0, licenseLeadDays).Format(time.DateOnly), true
	}
	return "", "", false
}

// checkLicenseMetadata accepts a missing, empty or valid licence end.
func checkLicenseMetadata(metadata json.RawMessage) error {
	var values struct {
		Until any `json:"license_until"`
	}
	// Metadata that is not an object has no licence.
	if err := json.Unmarshal(metadata, &values); err != nil || values.Until == nil || values.Until == "" {
		return nil
	}
	if text, ok := values.Until.(string); ok && validGridDate(text) {
		return nil
	}
	return &ValidationError{Message: "The end of the licence is not a valid date.", Fields: map[string][]string{"license_until": {"invalid"}}}
}

// LicenseNoticeStore reads and remembers announced licence ends.
type LicenseNoticeStore interface {
	DueLicenses(ctx context.Context, today, until string) ([]core.LicenseNotice, error)
	MarkLicenseNotice(ctx context.Context, notice core.LicenseNotice) error
}

// LicenseNoticeUsers finds the people to tell and their current rights.
type LicenseNoticeUsers interface {
	List(ctx context.Context) ([]core.User, error)
}

// LicenseNotices tells administrators and the person who uploaded a file
// when its licence ends soon and when it has ended. The file itself stays
// available: only people decide whether it has to go.
type LicenseNotices struct {
	Store  LicenseNoticeStore
	Users  LicenseNoticeUsers
	Access func(ctx context.Context, userID int64) (core.UserAccess, error)
	Notify func(ctx context.Context, userID int64, title, body, kind string) (core.Notification, error)
}

// Run announces everything that is due once and returns the file count.
func (n LicenseNotices) Run(ctx context.Context, now time.Time) (int, error) {
	due, err := n.Store.DueLicenses(ctx, now.Format(time.DateOnly), now.AddDate(0, 0, licenseLeadDays).Format(time.DateOnly))
	if err != nil || len(due) == 0 {
		return 0, err
	}
	users, err := n.Users.List(ctx)
	if err != nil {
		return 0, fmt.Errorf("licence recipients: %w", err)
	}
	for _, user := range users {
		if !user.Active {
			continue
		}
		access, err := n.Access(ctx, user.ID)
		if err != nil {
			return 0, fmt.Errorf("licence recipient rights: %w", err)
		}
		var lines []string
		count := 0
		for _, notice := range due {
			uploader := notice.CreatedBy != nil && *notice.CreatedBy == user.ID
			if !access.IsAdmin && (!uploader || !access.Allows(core.ElementAsset, notice.Path, core.RightView)) {
				continue
			}
			count++
			if count > maxNoticeLines {
				continue
			}
			format := "Ends on %s: %s"
			if notice.Stage == "expired" {
				format = "Ended on %s: %s"
			}
			lines = append(lines, fmt.Sprintf(messages.Localize(user.Language, format), notice.Until, notice.Path))
		}
		if count == 0 {
			continue
		}
		if count > maxNoticeLines {
			lines = append(lines, fmt.Sprintf(messages.Localize(user.Language, "and %d more"), count-maxNoticeLines))
		}
		if _, err := n.Notify(ctx, user.ID, messages.Localize(user.Language, "Licences of files are ending"), strings.Join(lines, "\n"), "license"); err != nil {
			return 0, fmt.Errorf("licence notification: %w", err)
		}
	}
	for _, notice := range due {
		if err := n.Store.MarkLicenseNotice(ctx, notice); err != nil {
			return 0, fmt.Errorf("remember licence notice: %w", err)
		}
	}
	return len(due), nil
}
