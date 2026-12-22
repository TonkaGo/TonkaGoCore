package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// The states of a translation. Unchecked means that nobody has confirmed
// it yet, outdated that the source has changed since the confirmation.
const (
	TranslationMissing   = "missing"
	TranslationUnchecked = "unchecked"
	TranslationOutdated  = "outdated"
	TranslationCurrent   = "current"
)

// maxTranslationRows is the number of rows of one answer.
const maxTranslationRows = 1000

type translationStatusStore interface {
	Documents(ctx context.Context) ([]core.TranslationDocument, error)
	Confirm(ctx context.Context, documentID, sourceID, userID int64, sourceHash string) error
}

// TranslationStatusService tells which pages and snippets lack a
// translation and which translations are behind their source.
type TranslationStatusService struct {
	Store     translationStatusStore
	Languages interface {
		ListActive(ctx context.Context) ([]core.Language, error)
	}
}

// TranslationRow is the state of one source in one language. DocumentID is
// zero for a missing translation.
type TranslationRow struct {
	SourceID        int64
	SourcePath      string
	SourceLanguage  string
	SourceHash      string
	SourceChangedAt time.Time
	Type            string
	Language        string
	Status          string
	DocumentID      int64
	Path            string
	Published       bool
	CheckedAt       *time.Time
	CheckedBy       string
}

// TranslationOverview has the counts before the filter.
type TranslationOverview struct {
	Rows      []TranslationRow
	Truncated bool
	Counts    map[string]int
	Languages []string
}

// TranslationFilter selects rows; empty fields do not filter. Without a
// status the confirmed translations are left out, except for one document.
type TranslationFilter struct {
	Status     string
	Language   string
	DocumentID int64
}

// Overview lists the states of all sources that the access may view.
func (s *TranslationStatusService) Overview(ctx context.Context, access core.UserAccess, filter TranslationFilter) (TranslationOverview, error) {
	overview := TranslationOverview{Rows: []TranslationRow{}, Languages: []string{}, Counts: map[string]int{
		TranslationMissing: 0, TranslationUnchecked: 0, TranslationOutdated: 0, TranslationCurrent: 0,
	}}
	if _, known := overview.Counts[filter.Status]; filter.Status != "" && !known {
		return overview, fmt.Errorf("%w: Unknown translation status", core.ErrInvalid)
	}
	rows, languages, err := s.rows(ctx, access)
	if err != nil {
		return overview, err
	}
	overview.Languages = languages
	for _, row := range rows {
		if filter.DocumentID != 0 && row.SourceID != filter.DocumentID && row.DocumentID != filter.DocumentID {
			continue
		}
		if filter.Language != "" && row.Language != filter.Language {
			continue
		}
		overview.Counts[row.Status]++
		if row.Status != filter.Status && (filter.Status != "" || (row.Status == TranslationCurrent && filter.DocumentID == 0)) {
			continue
		}
		if len(overview.Rows) == maxTranslationRows {
			overview.Truncated = true
			continue
		}
		overview.Rows = append(overview.Rows, row)
	}
	return overview, nil
}

// Confirm marks a translation as up to date with the source state that the
// user has seen (sourceHash). A newer source state is a conflict.
func (s *TranslationStatusService) Confirm(ctx context.Context, access core.UserAccess, documentID int64, sourceHash string) error {
	rows, _, err := s.rows(ctx, access)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.DocumentID != documentID {
			continue
		}
		if err := requireRight(access, core.ElementDocument, row.Path, core.RightSave); err != nil {
			return err
		}
		if row.SourceHash != sourceHash {
			return fmt.Errorf("%w: The source page was changed in the meantime. Load the list again", core.ErrConflict)
		}
		return s.Store.Confirm(ctx, documentID, row.SourceID, access.UserID, sourceHash)
	}
	return core.ErrNotFound
}

// rows computes the state of every source and language. A website only
// needs the active languages that at least one of its pages uses.
func (s *TranslationStatusService) rows(ctx context.Context, access core.UserAccess) ([]TranslationRow, []string, error) {
	active, err := s.Languages.ListActive(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("translation languages: %w", err)
	}
	documents, err := s.Store.Documents(ctx)
	if err != nil {
		return nil, nil, err
	}
	codes, defaultLanguage := make([]string, 0, len(active)), ""
	for _, language := range active {
		codes = append(codes, language.Code)
		if language.IsDefault {
			defaultLanguage = language.Code
		}
	}
	type siteLanguage struct {
		site int64
		code string
	}
	type siteGroup struct{ site, group int64 }
	used, groups := map[siteLanguage]bool{}, map[siteGroup][]core.TranslationDocument{}
	order := []siteGroup{}
	for _, document := range documents {
		if document.Language == "" {
			continue
		}
		used[siteLanguage{document.SiteID, document.Language}] = true
		// Documents without a group stand alone under their negative id.
		key := siteGroup{document.SiteID, -document.ID}
		if document.GroupID != nil {
			key.group = *document.GroupID
		}
		if _, known := groups[key]; !known {
			order = append(order, key)
		}
		groups[key] = append(groups[key], document)
	}
	rows := []TranslationRow{}
	for _, key := range order {
		members := groups[key]
		source := members[0]
		for _, member := range members {
			if member.Language == defaultLanguage || (source.Language != defaultLanguage && member.ID < source.ID) {
				source = member
			}
		}
		// A page in another language without links has no known source.
		if len(members) == 1 && source.Language != defaultLanguage && used[siteLanguage{key.site, defaultLanguage}] {
			continue
		}
		// The root page exists once per website. Without a link it only leads
		// to the language pages.
		if len(members) == 1 && source.Path == "/" {
			continue
		}
		if !visibleDocument(access, source.Path) {
			continue
		}
		for _, code := range codes {
			if code == source.Language || !used[siteLanguage{key.site, code}] {
				continue
			}
			row := TranslationRow{
				SourceID: source.ID, SourcePath: source.Path, SourceLanguage: source.Language, SourceHash: source.Hash,
				SourceChangedAt: source.ChangedAt, Type: source.Type, Language: code, Status: TranslationMissing,
			}
			hidden := false
			for _, member := range members {
				if member.Language != code {
					continue
				}
				// Neither missing nor open for someone who may not see it.
				hidden = !visibleDocument(access, member.Path)
				row.DocumentID, row.Path, row.Published = member.ID, member.Path, member.Published
				row.Status = TranslationUnchecked
				if member.CheckedSourceID == source.ID {
					row.CheckedAt, row.CheckedBy, row.Status = member.CheckedAt, member.CheckedBy, TranslationCurrent
					if member.CheckedHash != source.Hash {
						row.Status = TranslationOutdated
					}
				}
			}
			if !hidden {
				rows = append(rows, row)
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].SourcePath < rows[j].SourcePath })
	return rows, codes, nil
}

func visibleDocument(access core.UserAccess, path string) bool {
	return access.Allows(core.ElementDocument, path, core.RightList) && access.Allows(core.ElementDocument, path, core.RightView)
}
