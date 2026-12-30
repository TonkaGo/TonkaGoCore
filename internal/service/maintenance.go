package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

const (
	// One row per scope, so two people never overwrite each other's website.
	settingMaintenancePrefix = "maintenance."
	// Visitors and other instances follow a change after this time at the latest.
	maintenanceCacheTime = 2 * time.Second

	maintenanceMaxTitle     = 150
	maintenanceMaxText      = 2000
	maintenanceMaxLanguages = 50
)

// MaintenanceText is what visitors read in one language. It is plain text.
type MaintenanceText struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Maintenance locks a website for visitors. SiteID 0 stands for all websites.
type Maintenance struct {
	SiteID  int64                      `json:"-"`
	Enabled bool                       `json:"enabled"`
	Until   *time.Time                 `json:"until,omitempty"`
	Texts   map[string]MaintenanceText `json:"texts,omitempty"`
}

// MaintenanceService stores the lock and answers for every page request.
type MaintenanceService struct {
	store SettingsStore

	mu      sync.Mutex
	loaded  time.Time
	current map[int64]Maintenance
}

func NewMaintenanceService(store SettingsStore) *MaintenanceService {
	return &MaintenanceService{store: store}
}

// AnyActive reports whether at least one website is locked.
func (s *MaintenanceService) AnyActive(ctx context.Context) bool {
	if s == nil {
		return false
	}
	s.Active(ctx, 0) // refreshes the cached state
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, lock := range s.current {
		if lock.Enabled {
			return true
		}
	}
	return false
}

// Active returns the lock of a website, nil when it is open. The setting of
// the website wins over the one for all websites.
func (s *MaintenanceService) Active(ctx context.Context, siteID int64) *Maintenance {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded.IsZero() || time.Since(s.loaded) >= maintenanceCacheTime {
		readCtx, cancel := context.WithTimeout(ctx, maintenanceCacheTime)
		scopes, err := s.List(readCtx)
		cancel()
		if err != nil {
			// Keep the last known state: a failed read neither opens nor
			// locks a website.
			slog.ErrorContext(ctx, "maintenance setting not readable", "error", err)
		} else {
			s.current = scopes
			s.loaded = time.Now()
		}
	}
	for _, scope := range []int64{siteID, 0} {
		if entry, ok := s.current[scope]; ok && entry.Enabled {
			return &entry
		}
	}
	return nil
}

// List returns the stored settings by website, 0 for all websites.
func (s *MaintenanceService) List(ctx context.Context) (map[int64]Maintenance, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	scopes := map[int64]Maintenance{}
	for _, row := range rows {
		suffix, ok := strings.CutPrefix(row.Key, settingMaintenancePrefix)
		if !ok {
			continue
		}
		siteID, err := strconv.ParseInt(suffix, 10, 64)
		if err != nil || siteID < 0 {
			continue
		}
		var entry Maintenance
		if err := json.Unmarshal(row.Value, &entry); err != nil {
			return nil, fmt.Errorf("maintenance setting %d: %w", siteID, err)
		}
		entry.SiteID = siteID
		scopes[siteID] = entry
	}
	return scopes, nil
}

// Save stores the setting of one website. The caller checks that it exists.
func (s *MaintenanceService) Save(ctx context.Context, access core.UserAccess, next Maintenance) error {
	if !CanManageMaintenance(access, next.SiteID) {
		return core.ErrForbidden
	}
	texts, err := cleanMaintenanceTexts(next.Texts)
	if err != nil {
		return err
	}
	next.Texts = texts
	if err := s.write(ctx, next); err != nil {
		return err
	}
	slog.InfoContext(ctx, "maintenance setting changed", "site", next.SiteID, "enabled", next.Enabled, "user", access.UserID)
	return nil
}

// Switch turns the lock on or off and keeps the texts. It serves the command
// line, where the server account is the authorization.
func (s *MaintenanceService) Switch(ctx context.Context, siteID int64, enabled bool, until *time.Time) error {
	scopes, err := s.List(ctx)
	if err != nil {
		return err
	}
	entry := scopes[siteID]
	entry.SiteID, entry.Enabled, entry.Until = siteID, enabled, until
	return s.write(ctx, entry)
}

func (s *MaintenanceService) write(ctx context.Context, entry Maintenance) error {
	if entry.SiteID < 0 {
		return core.ErrNotFound
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if err := s.store.Upsert(ctx, settingMaintenancePrefix+strconv.FormatInt(entry.SiteID, 10), raw); err != nil {
		return err
	}
	s.mu.Lock()
	s.loaded = time.Time{}
	s.mu.Unlock()
	return nil
}

// CanManageMaintenance reports whether a user may lock a website. All
// websites need the permission without a restriction to single websites.
func CanManageMaintenance(access core.UserAccess, siteID int64) bool {
	return access.AllowsSite(PermissionSettingsManage, siteID)
}

func cleanMaintenanceTexts(texts map[string]MaintenanceText) (map[string]MaintenanceText, error) {
	invalid := func(field string) error {
		return &ValidationError{Message: "Invalid value.", Fields: map[string][]string{field: {"invalid"}}}
	}
	if len(texts) > maintenanceMaxLanguages {
		return nil, invalid("texts")
	}
	clean := map[string]MaintenanceText{}
	for language, text := range texts {
		if !languageCodePattern.MatchString(language) {
			return nil, invalid("texts")
		}
		title := strings.TrimSpace(text.Title)
		body := strings.TrimSpace(strings.ReplaceAll(text.Text, "\r\n", "\n"))
		if utf8.RuneCountInString(title) > maintenanceMaxTitle || strings.ContainsFunc(title, unicode.IsControl) {
			return nil, invalid("title")
		}
		if utf8.RuneCountInString(body) > maintenanceMaxText || strings.ContainsFunc(body, func(r rune) bool { return r != '\n' && r != '\t' && unicode.IsControl(r) }) {
			return nil, invalid("text")
		}
		if title != "" || body != "" {
			clean[language] = MaintenanceText{Title: title, Text: body}
		}
	}
	return clean, nil
}
