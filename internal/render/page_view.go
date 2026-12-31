package render

import (
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// defaultLayout surrounds a page when nothing else is chosen.
const defaultLayout = "site/layout.html"

// PageView names the page template and the layout of a document. The
// controller decides first: its fixed view, then its own template
// (site/documents/<action>.html) when the theme has that file. The
// template of the document is the fallback.
func (e *TemplateEngine) PageView(documentTemplate string, controller site.Resolution) (page, layout string) {
	page, layout = documentTemplate, defaultLayout
	if controller.View != "" {
		page = controller.View
	} else if controller.Template != "" {
		if _, ok := e.source(controller.Template); ok {
			page = controller.Template
		}
	}
	if controller.Layout != "" {
		layout = controller.Layout
	}
	return page, layout
}

// ResponseView applies the view and the layout that a controller chose
// while it ran (RenderView, Layout). They win over PageView.
func ResponseView(response *site.Response, page, layout string) (string, string, error) {
	if view := response.View(); view != "" {
		if !site.ValidView(view) {
			return "", "", fmt.Errorf("page controller: invalid view %q", view)
		}
		page = view
	}
	if chosen := response.Layout(); chosen != "" {
		if !site.ValidView(chosen) {
			return "", "", fmt.Errorf("page controller: invalid layout %q", chosen)
		}
		layout = chosen
	}
	return page, layout, nil
}
