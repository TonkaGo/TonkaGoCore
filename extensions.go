package tonkago

// Optional bundle extension points that reach public pages and the
// studio start page.

import (
	"context"
	"html/template"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Types of the head and dashboard extension points.
type (
	// HeadPage describes the public page a head contribution is for.
	HeadPage = core.HeadPage
	// DashboardWidget is a declarative card on the studio dashboard.
	DashboardWidget = core.DashboardWidget
	// DashboardStat is one figure of a dashboard widget.
	DashboardStat = core.DashboardStat
	// DashboardItem is one list row of a dashboard widget.
	DashboardItem = core.DashboardItem
)

// HeadProvider is an optional Bundle extension point: the returned
// markup is added to the <head> of every public page whose layout
// prints {{ .Doc.SeoHead }} (analytics snippets, site verification
// tags). Never called in the editor preview; return "" for nothing.
type HeadProvider interface {
	HeadHTML(ctx context.Context, page HeadPage) template.HTML
}

// DashboardProvider is an optional Bundle extension point: the widgets
// appear as cards on the studio dashboard. The bundle checks the
// user's rights itself (host.UserAccess + host.Can); a returned error
// only hides the bundle's cards.
type DashboardProvider interface {
	DashboardWidgets(ctx context.Context, userID int64) ([]DashboardWidget, error)
}
