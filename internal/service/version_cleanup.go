package service

import (
	"context"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
)

// ElementVersionsStore is the version persistence the cleanup job needs.
type ElementVersionsStore interface {
	ListVersionedElements(ctx context.Context) ([]versioning.VersionedElement, error)
	ListForCleanup(ctx context.Context, elementType core.ElementType, elementID int64) ([]versioning.VersionMeta, error)
	Delete(ctx context.Context, elementType core.ElementType, elementID int64, numbers []int) (int64, error)
	DeleteStaleDrafts(ctx context.Context, days int) (int64, error)
}

// VersionRetention carries the configured cleanup bounds per element type
// (ARCHITECTURE.md §5.7, rule 9). Values come from the config.
type VersionRetention struct {
	KeepStepsDocuments int
	KeepDaysDocuments  int
	KeepStepsAssets    int
	KeepDaysAssets     int
	KeepStepsObjects   int
	KeepDaysObjects    int
}

// Retention returns the retention settings of the runtime config.
func (c Config) Retention() VersionRetention {
	return VersionRetention{
		KeepStepsDocuments: c.VersionsKeepStepsDocuments,
		KeepDaysDocuments:  c.VersionsKeepDaysDocuments,
		KeepStepsAssets:    c.VersionsKeepStepsAssets,
		KeepDaysAssets:     c.VersionsKeepDaysAssets,
		KeepStepsObjects:   c.VersionsKeepStepsObjects,
		KeepDaysObjects:    c.VersionsKeepDaysObjects,
	}
}

// CleanupReport summarizes one cleanup run.
type CleanupReport struct {
	ElementsScanned int
	VersionsDeleted int
	DraftsDeleted   int
	// Deleted lists the (element type, element id, version number) triples
	// that were removed or, in a dry run, would have been removed.
	Deleted []DeletedVersion
	DryRun  bool
}

// DeletedVersion names one removed (or hypothetical) version.
type DeletedVersion struct {
	ElementType core.ElementType
	ElementID   int64
	Number      int
}

// VersionService runs the periodic cleanup: versions outside every
// protection are deleted, stale drafts are removed, and nothing happens
// to the newest keepSteps versions regardless of their age.
type VersionService struct {
	versions  ElementVersionsStore
	retention VersionRetention
	// retentionProvider overrides the static retention per run (the
	// effective settings with ENV precedence).
	retentionProvider func(ctx context.Context) (VersionRetention, error)
}

func NewVersionService(versions ElementVersionsStore, retention VersionRetention) *VersionService {
	return &VersionService{versions: versions, retention: retention}
}

// SetRetentionProvider wires the effective retention resolution (ENV
// precedence over the studio settings).
func (s *VersionService) SetRetentionProvider(provider func(ctx context.Context) (VersionRetention, error)) {
	s.retentionProvider = provider
}

// effectiveRetention resolves the retention of this run.
func (s *VersionService) effectiveRetention(ctx context.Context) (VersionRetention, error) {
	if s.retentionProvider != nil {
		return s.retentionProvider(ctx)
	}
	return s.retention, nil
}

// Cleanup evaluates every element with versions. With dryRun the report
// lists the candidates without deleting anything.
func (s *VersionService) Cleanup(ctx context.Context, now time.Time, dryRun bool) (CleanupReport, error) {
	report := CleanupReport{DryRun: dryRun}
	retention, err := s.effectiveRetention(ctx)
	if err != nil {
		return report, err
	}
	s.retention = retention

	elements, err := s.versions.ListVersionedElements(ctx)
	if err != nil {
		return report, err
	}

	for _, element := range elements {
		report.ElementsScanned++
		metas, err := s.versions.ListForCleanup(ctx, element.ElementType, element.ElementID)
		if err != nil {
			return report, err
		}
		keepSteps, keepDays := s.retentionFor(element.ElementType)
		candidates := versioning.SelectCleanupCandidates(metas, keepSteps, keepDays, now)
		if len(candidates) == 0 {
			continue
		}
		for _, number := range candidates {
			report.Deleted = append(report.Deleted, DeletedVersion{
				ElementType: element.ElementType,
				ElementID:   element.ElementID,
				Number:      number,
			})
		}
		if dryRun {
			continue
		}
		deleted, err := s.versions.Delete(ctx, element.ElementType, element.ElementID, candidates)
		if err != nil {
			return report, err
		}
		report.VersionsDeleted += int(deleted)
	}

	if !dryRun {
		deleted, err := s.versions.DeleteStaleDrafts(ctx, 30)
		if err != nil {
			return report, err
		}
		report.DraftsDeleted = int(deleted)
	}
	return report, nil
}

func (s *VersionService) retentionFor(elementType core.ElementType) (int, int) {
	switch elementType {
	case core.ElementDocument:
		return s.retention.KeepStepsDocuments, s.retention.KeepDaysDocuments
	case core.ElementAsset:
		return s.retention.KeepStepsAssets, s.retention.KeepDaysAssets
	default:
		return s.retention.KeepStepsObjects, s.retention.KeepDaysObjects
	}
}
