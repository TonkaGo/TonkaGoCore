package tonkago

import (
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"sort"
	"strings"
)

func bundleLabelRows(b Bundle) []core.Translation {
	provider, ok := b.(LabelProvider)
	if !ok {
		return nil
	}
	prefix := "bundle." + b.Manifest().Key + "."
	labels := provider.Labels()
	keys := map[string]bool{}
	var rows []core.Translation
	for language, texts := range labels {
		for key, text := range texts {
			if text == "" {
				continue
			}
			keys[key] = true
			rows = append(rows, core.Translation{Domain: "studio", Key: prefix + key, Language: language, Text: text})
		}
	}
	for key := range keys {
		if labels["en"][key] == "" {
			rows = append(rows, core.Translation{Domain: "studio", Key: prefix + key, Language: "en", Text: key})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Key == rows[j].Key {
			return rows[i].Language < rows[j].Language
		}
		return rows[i].Key < rows[j].Key
	})
	return rows
}

// LabelProvider is an optional Bundle extension point: translations of
// the texts a bundle declares in its manifest and its Integration (menu
// entries, rights, tabs, panels, actions). The declared text is the
// English default and the key; Labels maps language -> declared text ->
// translation. The host translates every answer to the language of the
// signed-in user, a missing entry shows the declared text.
type LabelProvider interface {
	Labels() map[string]map[string]string
}

// labelTranslator returns the translation function of a bundle.
func labelTranslator(bundleImpl Bundle) func(language, text string) string {
	provider, ok := bundleImpl.(LabelProvider)
	if !ok {
		return nil
	}
	labels := provider.Labels()
	return func(language, text string) string {
		language = strings.ToLower(language)
		base, _, _ := strings.Cut(strings.ReplaceAll(language, "_", "-"), "-")
		for _, code := range []string{language, base} {
			if translated := labels[code][text]; translated != "" {
				return translated
			}
		}
		return text
	}
}

// Translate returns the declaration with every visible text passed
// through translate. Keys, routes and permissions stay as they are.
func (in Integration) Translate(translate func(text string) string) Integration {
	text := func(value string) string {
		if value == "" {
			return ""
		}
		return translate(value)
	}
	out := in
	out.Tabs = append([]TabSpec(nil), in.Tabs...)
	for i := range out.Tabs {
		out.Tabs[i].Title = text(out.Tabs[i].Title)
	}
	out.Nav = append([]NavSpec(nil), in.Nav...)
	for i := range out.Nav {
		out.Nav[i].Label = text(out.Nav[i].Label)
	}
	out.ContextMenus = append([]ElementActionSpec(nil), in.ContextMenus...)
	for i := range out.ContextMenus {
		out.ContextMenus[i].Label = text(out.ContextMenus[i].Label)
	}
	out.EditorActions = append([]ElementActionSpec(nil), in.EditorActions...)
	for i := range out.EditorActions {
		out.EditorActions[i].Label = text(out.EditorActions[i].Label)
	}
	out.WysiwygActions = append([]WysiwygActionSpec(nil), in.WysiwygActions...)
	for i := range out.WysiwygActions {
		out.WysiwygActions[i].Label = text(out.WysiwygActions[i].Label)
	}
	out.DocumentPanels = append([]DocumentPanelSpec(nil), in.DocumentPanels...)
	for i := range out.DocumentPanels {
		panel := &out.DocumentPanels[i]
		panel.Label, panel.GroupLabel = text(panel.Label), text(panel.GroupLabel)
		panel.Description, panel.Placeholder = text(panel.Description), text(panel.Placeholder)
	}
	out.ImageTools = append([]ImageToolSpec(nil), in.ImageTools...)
	for i := range out.ImageTools {
		tool := &out.ImageTools[i]
		tool.Label, tool.Description, tool.Placeholder = text(tool.Label), text(tool.Description), text(tool.Placeholder)
		tool.Presets = append([]ImageToolPreset(nil), tool.Presets...)
		for j := range tool.Presets {
			tool.Presets[j].Label = text(tool.Presets[j].Label)
		}
	}
	out.AssetTextTools = append([]AssetTextToolSpec(nil), in.AssetTextTools...)
	for i := range out.AssetTextTools {
		tool := &out.AssetTextTools[i]
		tool.Label, tool.Description = text(tool.Label), text(tool.Description)
	}
	return out
}
