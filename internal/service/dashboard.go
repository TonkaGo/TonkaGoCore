package service

// Studio dashboard: overview figures and recent activity. Every figure
// respects the caller's rights — counts only where the user may list the
// element kind at the root, recent changes and schedules only for
// elements the user may view.

import (
	"context"
	"log/slog"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

const (
	dashboardRecentLimit   = 10
	dashboardScheduleLimit = 6
	// Rows fetched before the rights filter (hidden ones drop out).
	dashboardFetchLimit = 120
)

// DashboardCount is a count with its published share.
type DashboardCount struct {
	Total     int64 `json:"total"`
	Published int64 `json:"published"`
}

// DashboardAssets summarises the asset files.
type DashboardAssets struct {
	Total  int64                `json:"total"`
	Bytes  int64                `json:"bytes"`
	ByType []DashboardAssetType `json:"by_type"`
}

// DashboardAssetType is one asset type of the summary.
type DashboardAssetType struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
	Bytes int64  `json:"bytes"`
}

// DashboardElement is one recently changed element.
type DashboardElement struct {
	Kind      string    `json:"kind"`
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Type      string    `json:"type"`
	Published bool      `json:"published"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DashboardSchedule is one upcoming publish/unpublish.
type DashboardSchedule struct {
	Kind        string    `json:"kind"`
	ID          int64     `json:"id"`
	Path        string    `json:"path"`
	Action      string    `json:"action"`
	ScheduledAt time.Time `json:"scheduled_at"`
	Failed      bool      `json:"failed"`
}

// DashboardOverview is the dashboard payload; a nil count means the
// user may not see that figure.
type DashboardOverview struct {
	Documents *DashboardCount     `json:"documents"`
	Objects   *DashboardCount     `json:"objects"`
	Assets    *DashboardAssets    `json:"assets"`
	Classes   *int64              `json:"classes"`
	Recent    []DashboardElement  `json:"recent"`
	Schedules []DashboardSchedule `json:"schedules"`
	// Widgets are the cards bundles add (DashboardProvider).
	Widgets []core.DashboardWidget `json:"widgets"`
}

// DashboardService builds the overview.
type DashboardService struct {
	store   *store.Dashboard
	sources []core.DashboardWidgetSource
}

// SetWidgetSources wires the bundle widget providers.
func (s *DashboardService) SetWidgetSources(sources []core.DashboardWidgetSource) {
	s.sources = sources
}

func NewDashboardService(dashboard *store.Dashboard) *DashboardService {
	return &DashboardService{store: dashboard}
}

func elementTypeOfKind(kind string) core.ElementType {
	switch kind {
	case core.ElementKindAsset:
		return core.ElementAsset
	case core.ElementKindObject:
		return core.ElementObject
	}
	return core.ElementDocument
}

// Overview returns the dashboard figures for one user.
func (s *DashboardService) Overview(ctx context.Context, userID int64, access core.UserAccess) (DashboardOverview, error) {
	overview := DashboardOverview{Recent: []DashboardElement{}, Schedules: []DashboardSchedule{}, Widgets: []core.DashboardWidget{}}
	listable := func(element core.ElementType) bool {
		return access.Allows(element, "/", core.RightList)
	}
	if listable(core.ElementDocument) {
		count, err := s.store.DocumentCounts(ctx)
		if err != nil {
			return overview, err
		}
		overview.Documents = &DashboardCount{Total: count.Total, Published: count.Published}
	}
	if listable(core.ElementObject) {
		count, err := s.store.ObjectCounts(ctx)
		if err != nil {
			return overview, err
		}
		overview.Objects = &DashboardCount{Total: count.Total, Published: count.Published}
	}
	if listable(core.ElementAsset) {
		usage, err := s.store.AssetUsageByType(ctx)
		if err != nil {
			return overview, err
		}
		assets := &DashboardAssets{ByType: []DashboardAssetType{}}
		for _, item := range usage {
			assets.Total += item.Count
			assets.Bytes += item.Bytes
			assets.ByType = append(assets.ByType, DashboardAssetType{Type: item.Type, Count: item.Count, Bytes: item.Bytes})
		}
		overview.Assets = assets
	}
	if access.IsAdmin || access.HasPermission(PermissionClassesManage) {
		count, err := s.store.ClassCount(ctx)
		if err != nil {
			return overview, err
		}
		overview.Classes = &count
	}
	recent, err := s.store.Recent(ctx, dashboardFetchLimit)
	if err != nil {
		return overview, err
	}
	for _, item := range recent {
		if len(overview.Recent) >= dashboardRecentLimit {
			break
		}
		if !access.Allows(elementTypeOfKind(item.Kind), item.Path, core.RightView) {
			continue
		}
		overview.Recent = append(overview.Recent, DashboardElement{
			Kind: item.Kind, ID: item.ID, Name: item.Name, Path: item.Path, Type: item.Type,
			Published: item.Published, UpdatedAt: item.UpdatedAt,
		})
	}
	schedules, err := s.store.PendingSchedules(ctx, dashboardFetchLimit)
	if err != nil {
		return overview, err
	}
	for _, item := range schedules {
		if len(overview.Schedules) >= dashboardScheduleLimit {
			break
		}
		if item.Path == "" || !access.Allows(elementTypeOfKind(item.Kind), item.Path, core.RightView) {
			continue
		}
		overview.Schedules = append(overview.Schedules, DashboardSchedule{
			Kind: item.Kind, ID: item.ID, Path: item.Path, Action: item.Action,
			ScheduledAt: item.ScheduledAt, Failed: item.Failed,
		})
	}
	// A failing provider only hides its own card.
	for _, source := range s.sources {
		widgets, err := source(ctx, userID)
		if err != nil {
			slog.WarnContext(ctx, "dashboard widget provider failed", "error", err)
			continue
		}
		overview.Widgets = append(overview.Widgets, widgets...)
	}
	return overview, nil
}
