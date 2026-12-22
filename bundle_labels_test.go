package tonkago

import (
	"net/http"
	"testing"
)

type labelBundle struct{}

func (labelBundle) Manifest() BundleManifest   { return BundleManifest{Key: "x"} }
func (labelBundle) AdminHandler() http.Handler { return nil }
func (labelBundle) Labels() map[string]map[string]string {
	return map[string]map[string]string{"de": {"AI": "KI", "Check page": "Seite prüfen"}}
}

func TestBundleLabels(t *testing.T) {
	translate := labelTranslator(labelBundle{})
	for _, test := range [][3]string{
		{"de", "AI", "KI"}, {"de-CH", "AI", "KI"}, {"DE", "AI", "KI"}, {"en", "AI", "AI"}, {"", "AI", "AI"}, {"de", "Other", "Other"},
	} {
		if got := translate(test[0], test[1]); got != test[2] {
			t.Errorf("translate(%q, %q) = %q, want %q", test[0], test[1], got, test[2])
		}
	}
	in := Integration{
		Tabs:           []TabSpec{{Kind: "x", Title: "AI"}},
		EditorActions:  []ElementActionSpec{{Key: "check", Label: "Check page"}},
		DocumentPanels: []DocumentPanelSpec{{Key: "AI", Label: "AI", GroupLabel: "AI"}},
		ImageTools:     []ImageToolSpec{{Key: "i", Label: "AI", Presets: []ImageToolPreset{{Key: "p", Label: "AI"}}}},
		AssetTextTools: []AssetTextToolSpec{{Key: "AI", Label: "AI"}},
	}
	out := in.Translate(func(text string) string { return translate("de", text) })
	if out.Tabs[0].Title != "KI" || out.EditorActions[0].Label != "Seite prüfen" || out.DocumentPanels[0].GroupLabel != "KI" ||
		out.DocumentPanels[0].Key != "AI" || out.DocumentPanels[0].Description != "" || out.ImageTools[0].Presets[0].Label != "KI" ||
		out.AssetTextTools[0] != (AssetTextToolSpec{Key: "AI", Label: "KI"}) {
		t.Errorf("translated = %+v", out)
	}
	if in.Tabs[0].Title != "AI" || in.ImageTools[0].Presets[0].Label != "AI" || in.AssetTextTools[0].Label != "AI" {
		t.Error("the declaration itself was changed")
	}
}

func TestLabelCatalog(t *testing.T) {
	rows := collectBundleCatalogs([]Bundle{labelBundle{}})
	if len(rows) != 4 {
		t.Fatalf("%+v", rows)
	}
	for _, row := range rows {
		if row.Domain != "studio" || row.Key != "bundle.x.AI" && row.Key != "bundle.x.Check page" || row.Language == "en" && row.Key != "bundle.x."+row.Text {
			t.Fatal(row)
		}
	}
}
