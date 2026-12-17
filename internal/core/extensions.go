package core

// Extension points that bundles fill: extra <head> markup for public
// pages and cards for the studio dashboard.

import (
	"context"
	"html/template"
)

// HeadPage describes the public page a head contribution is rendered for.
type HeadPage struct {
	DocumentID int64
	Path       string
	// URL is the absolute URL of the page.
	URL      string
	Language string
	SiteKey  string
}

// HeadContributor returns extra markup for the <head> of a public page
// (analytics snippets, verification tags). It must be cheap and must not
// fail the page: return "" to add nothing.
type HeadContributor func(ctx context.Context, page HeadPage) template.HTML

// DashboardStat is one figure of a dashboard widget.
type DashboardStat struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Sub   string `json:"sub,omitempty"`
}

// DashboardItem is one row of a dashboard widget list.
type DashboardItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Value    string `json:"value,omitempty"`
}

// DashboardWidget is a declarative card a bundle adds to the studio
// dashboard (figures and/or a short list; no bundle JS is run).
type DashboardWidget struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"`
	// Link is an admin route (e.g. /admin/plugins/seo) the card opens.
	Link  string          `json:"link,omitempty"`
	Stats []DashboardStat `json:"stats,omitempty"`
	Items []DashboardItem `json:"items,omitempty"`
}

// DashboardWidgetSource returns the widgets of one provider for a user;
// it checks the user's rights itself (an empty result hides the card).
type DashboardWidgetSource func(ctx context.Context, userID int64) ([]DashboardWidget, error)
