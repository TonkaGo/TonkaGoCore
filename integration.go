package tonkago

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"
)

// This file is the flexible bundle-to-studio integration interface
// (ARCHITECTURE.md §Erweiterbarkeit): a bundle declares, in Go, how
// it wants to appear inside the studio — navigation, native tabs,
// tree context-menu entries, field widgets, editor-toolbar and
// WYSIWYG actions, and API-backed element actions. Everything stays
// in the bundle: the host derives the studio module JS from the
// declaration (StudioModuleJS) and serves it, so bundles never
// hand-write SDK wiring again, and several bundles can register
// side by side through the same contract.
//
// Two registration styles compose freely:
//   - Declarative (this file): Integration() on the manifest; the
//     host generates the module. Actions call the bundle's own admin
//     endpoints with the studio session (same-origin, CSRF token
//     from /auth/me), so all logic remains in bundle Go code.
//   - Native module (BundleManifest.StudioModule): a bundle that
//     needs full custom React (sdk.registerTab etc.) keeps its own
//     JS. Both may be used by one bundle; generated code runs first.

// IntegrationKind values for ElementActionSpec.Kind.
const (
	IntegrationKindDocument = "document"
	IntegrationKindObject   = "object"
	IntegrationKindAsset    = "asset"
)

// Integration is the declarative studio integration of one bundle.
type Integration struct {
	// Tabs are native workspace tabs. Each tab renders an iframe of
	// the bundle's own admin page (TabSpec.Route, relative to the
	// plugin prefix) inside a studio tab — no custom JS needed.
	Tabs []TabSpec `json:"tabs,omitempty"`
	// Nav mirrors native tabs into the extensions navigation.
	// Entries with Module set open the named tab.
	Nav []NavSpec `json:"nav,omitempty"`
	// ContextMenus add right-click entries to the three trees.
	// ActionEndpoint (relative to the plugin prefix, e.g.
	// "/actions/translate-page") is POSTed JSON
	// {kind,id,key,path,type} with the session + CSRF header; the
	// bundle answers and the studio shows toast feedback.
	ContextMenus []ElementActionSpec `json:"context_menus,omitempty"`
	// EditorActions appear in the document/object editor header
	// ("Mehr" area of the action footer). Same endpoint contract.
	EditorActions []ElementActionSpec `json:"editor_actions,omitempty"`
	// WysiwygActions appear in the shared rich-text toolbar of the
	// studio object/document editors. The endpoint receives
	// {text,selection,field} and answers {text} (replacement).
	WysiwygActions []WysiwygActionSpec `json:"wysiwyg_actions,omitempty"`
	// FieldWidgets override the editor widget of one field type
	// (kind = field type name). Widget is a small declarative
	// renderer: "select" (options from the field), "text",
	// "textarea", "checkbox", "number". Rich custom widgets stay
	// available through the native studio module.
	FieldWidgets []FieldWidgetSpec `json:"field_widgets,omitempty"`
	// DocumentPanels add a prompt panel to the settings sidebar of the
	// page editor (e.g. "page builder with AI"). The studio renders
	// the chat-style panel; for each prompt it POSTs
	// {id, prompt, area, language, areas, bricks, history} to
	// ActionEndpoint and expects {message, changed}. When changed is
	// true the studio reloads the page, so the result shows in the
	// editor. The bundle itself writes the draft through its host.
	DocumentPanels []DocumentPanelSpec `json:"document_panels,omitempty"`
	// ImageTools add a tool to the toolbar of the studio image editor
	// (assets, "Bearbeiten"). The editor collects a prompt (or preset)
	// and an optional mask painted on the image and POSTs
	// {action:"generate", asset_id, prompt, preset, mask} to
	// ActionEndpoint; the bundle answers {message, token, preview_url,
	// width, height}. The editor shows the preview on its canvas;
	// {action:"apply", asset_id, token} stores it as a new asset version
	// (bundle.ImageAssetHost), {action:"discard", token} drops it.
	// preview_url must stay inside the bundle's plugin prefix.
	ImageTools []ImageToolSpec `json:"image_tools,omitempty"`
	// AssetTextTools add a button to the metadata of an image that
	// suggests texts and tags. The studio POSTs {asset_id, tags:[{id,
	// name}]} to ActionEndpoint and expects {texts:{<language>:{alt,
	// title, description}}, tags:[id]}. It only offers known tags and
	// saves nothing by itself: the user picks the suggestions, and saving
	// uses the normal endpoints with the rights of the user.
	AssetTextTools []AssetTextToolSpec `json:"asset_text_tools,omitempty"`
}

// AssetTextToolSpec is one suggestion tool of the image metadata.
type AssetTextToolSpec struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Icon           string `json:"icon,omitempty"`
	Description    string `json:"description,omitempty"`
	ActionEndpoint string `json:"action_endpoint"`
	// Permission hides the tool for users without this global
	// permission (the endpoint checks it again).
	Permission string `json:"permission,omitempty"`
}

// ImageToolSpec is one tool of the studio image editor toolbar.
type ImageToolSpec struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Icon           string `json:"icon,omitempty"`
	Description    string `json:"description,omitempty"`
	Placeholder    string `json:"placeholder,omitempty"`
	ActionEndpoint string `json:"action_endpoint"`
	// Permission hides the tool for users without this global
	// permission (the endpoint checks it again).
	Permission string            `json:"permission,omitempty"`
	Presets    []ImageToolPreset `json:"presets,omitempty"`
}

// ImageToolPreset is a one-click edit of an image tool (the bundle
// knows the prompt behind the key). NeedsMask asks the user to mark
// the area on the image first.
type ImageToolPreset struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Icon      string `json:"icon,omitempty"`
	NeedsMask bool   `json:"needs_mask,omitempty"`
}

// DocumentPanelSpec is one prompt panel in the page editor sidebar.
type DocumentPanelSpec struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Icon           string `json:"icon,omitempty"`
	Description    string `json:"description,omitempty"`
	Placeholder    string `json:"placeholder,omitempty"`
	ActionEndpoint string `json:"action_endpoint"`
	// HistoryEndpoint (optional) answers GET ?id=<document> with
	// {messages: [{role, text, user, at, proposal}]}, oldest first; the
	// panel shows it when the page is opened. The bundle writes the
	// history itself; requests of one prompt carry the same "run".
	HistoryEndpoint string `json:"history_endpoint,omitempty"`
	// Mode "areas" (default) sends one request per brick area; "page"
	// sends one request for the whole page and shows file proposals
	// with apply/undo (response "proposal", see docs).
	Mode string `json:"mode,omitempty"`
	// Permission hides the panel for users without this global
	// permission (the endpoint checks it again).
	Permission string `json:"permission,omitempty"`
	// Group merges panels into one sidebar section with a mode switch
	// (Label names the mode); GroupLabel and GroupIcon title the
	// section. A user who may use only one panel of the group sees it
	// without a switch.
	Group      string `json:"group,omitempty"`
	GroupLabel string `json:"group_label,omitempty"`
	GroupIcon  string `json:"group_icon,omitempty"`
}

// TabSpec is one native studio tab backed by a bundle admin page.
type TabSpec struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Route is the bundle admin path rendered in an iframe,
	// relative to the plugin prefix (e.g. "/translate").
	Route string `json:"route"`
	Icon  string `json:"icon,omitempty"`
	// Permission hides the entry for users without this global
	// permission (the host leaves it out of their generated module; the
	// endpoint checks it again).
	Permission string `json:"permission,omitempty"`
}

// NavSpec mirrors a tab (or external route) into studio navigation.
type NavSpec struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Icon    string `json:"icon,omitempty"`
	Module  string `json:"module,omitempty"`
	Route   string `json:"route,omitempty"`
	Parent  string `json:"parent,omitempty"`
	Sidebar bool   `json:"sidebar,omitempty"`
	// ReplacesPlugin hides the bundle's iframe navigation entries
	// while this entry is registered — the bundle shows one native
	// entry instead of duplicating its manifest menu.
	ReplacesPlugin string `json:"replaces_plugin,omitempty"`
	// Permission hides the entry for users without this global
	// permission (the host leaves it out of their generated module; the
	// endpoint checks it again).
	Permission string `json:"permission,omitempty"`
}

// ElementActionSpec is one API-backed action on a tree node or in an
// editor header. OnlyKinds restricts it to element kinds
// ("document"/"object"/"asset"); empty means all three.
type ElementActionSpec struct {
	// TargetLanguage asks Studio to select an active language before posting.
	TargetLanguage  bool     `json:"target_language,omitempty"`
	TranslationTree bool     `json:"translation_tree,omitempty"`
	Key             string   `json:"key"`
	Label           string   `json:"label"`
	Icon            string   `json:"icon,omitempty"`
	Kind            string   `json:"kind,omitempty"`
	OnlyKinds       []string `json:"only_kinds,omitempty"`
	ActionEndpoint  string   `json:"action_endpoint"`
	// Permission hides the entry for users without this global
	// permission (the host leaves it out of their generated module; the
	// endpoint checks it again).
	Permission string `json:"permission,omitempty"`
}

// WysiwygActionSpec is one rich-text toolbar action.
type WysiwygActionSpec struct {
	Key            string `json:"key"`
	Label          string `json:"label"`
	Icon           string `json:"icon,omitempty"`
	ActionEndpoint string `json:"action_endpoint"`
	// Permission hides the entry for users without this global
	// permission (the host leaves it out of their generated module; the
	// endpoint checks it again).
	Permission string `json:"permission,omitempty"`
}

// FieldWidgetSpec declares the widget of one field type.
type FieldWidgetSpec struct {
	FieldType string `json:"field_type"`
	Widget    string `json:"widget"`
}

// IntegrationProvider is an optional Bundle extension point: bundles
// implementing it contribute their declarative studio integration.
type IntegrationProvider interface {
	Integration() Integration
}

// integrationModulePath is the well-known studio module path the host
// serves for declarative integrations (see app.go).
const integrationModulePath = "/integration-module.js"

// Allowed integration field-widget kinds (closed set; anything else
// is refused so a bundle cannot inject arbitrary renderers).
var integrationFieldWidgets = map[string]bool{
	"select": true, "text": true, "textarea": true, "checkbox": true, "number": true,
}

func validIntegrationKey(key string) bool {
	if key == "" || len(key) > 64 {
		return false
	}
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.':
		default:
			return false
		}
	}
	return true
}

// validRelativeEndpoint reports whether an action/tab endpoint stays
// inside the bundle plugin prefix: it must be a same-origin relative
// path without scheme, host, fragment or traversal. This prevents a
// declarative integration from pointing the studio (and its session
// cookies) at an attacker-controlled origin.
func validRelativeEndpoint(endpoint string) bool {
	if endpoint == "" || len(endpoint) > 256 {
		return false
	}
	if !strings.HasPrefix(endpoint, "/") || strings.HasPrefix(endpoint, "//") {
		return false
	}
	if strings.Contains(endpoint, "#") || strings.Contains(endpoint, "\\") || strings.Contains(endpoint, "..") {
		return false
	}
	if strings.Contains(endpoint, "://") {
		return false
	}
	for _, r := range endpoint {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validIntegrationLabel(label string) bool {
	if label == "" || !utf8.ValidString(label) || len(label) > 120 {
		return false
	}
	for _, r := range label {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// Validate checks one integration declaration. The host refuses an
// invalid declaration at startup rather than breaking the studio.
// Security invariants: keys are plain identifiers, endpoints are
// same-origin relative paths inside the plugin prefix, labels are
// bounded plain text (the studio renders them as text, never HTML).
func (in Integration) Validate() error {
	for _, permission := range in.permissions() {
		if !validPermissionExpr(permission) {
			return fmt.Errorf("integration: permission %q is invalid", permission)
		}
	}
	kinds := map[string]bool{}
	for _, tab := range in.Tabs {
		if !validIntegrationKey(tab.Kind) || !validIntegrationLabel(tab.Title) || !validRelativeEndpoint(tab.Route) {
			return fmt.Errorf("integration: tab needs a valid kind, label and same-origin route")
		}
		if kinds[tab.Kind] {
			return fmt.Errorf("integration: duplicate tab kind %q", tab.Kind)
		}
		kinds[tab.Kind] = true
	}
	for _, nav := range in.Nav {
		if !validIntegrationKey(nav.Key) || !validIntegrationLabel(nav.Label) {
			return fmt.Errorf("integration: nav entry needs a valid key and label")
		}
		if nav.Module == "" && nav.Route == "" {
			return fmt.Errorf("integration: nav %q needs module or route", nav.Key)
		}
		if nav.Route != "" && !validRelativeEndpoint(nav.Route) {
			return fmt.Errorf("integration: nav %q route must be a same-origin relative path", nav.Key)
		}
		if nav.Module != "" && !validIntegrationKey(nav.Module) {
			return fmt.Errorf("integration: nav %q module must be a plain identifier", nav.Key)
		}
	}
	actionKeys := map[string]bool{}
	for _, group := range [][]ElementActionSpec{in.ContextMenus, in.EditorActions} {
		for _, action := range group {
			if !validIntegrationKey(action.Key) || !validIntegrationLabel(action.Label) || !validRelativeEndpoint(action.ActionEndpoint) {
				return fmt.Errorf("integration: element action needs a valid key, label and same-origin endpoint")
			}
			if actionKeys[action.Key] {
				return fmt.Errorf("integration: duplicate element action key %q", action.Key)
			}
			actionKeys[action.Key] = true
			kindOK := func(k string) bool {
				return k == IntegrationKindDocument || k == IntegrationKindObject || k == IntegrationKindAsset
			}
			if action.Kind != "" && !kindOK(action.Kind) {
				return fmt.Errorf("integration: element action %q has invalid kind %q", action.Key, action.Kind)
			}
			for _, k := range action.OnlyKinds {
				if !kindOK(k) {
					return fmt.Errorf("integration: element action %q has invalid only_kinds entry %q", action.Key, k)
				}
			}
		}
	}
	for _, action := range in.WysiwygActions {
		if !validIntegrationKey(action.Key) || !validIntegrationLabel(action.Label) || !validRelativeEndpoint(action.ActionEndpoint) {
			return fmt.Errorf("integration: wysiwyg action needs a valid key, label and same-origin endpoint")
		}
	}
	for _, panel := range in.DocumentPanels {
		if !validIntegrationKey(panel.Key) || !validIntegrationLabel(panel.Label) || !validRelativeEndpoint(panel.ActionEndpoint) {
			return fmt.Errorf("integration: document panel needs a valid key, label and same-origin endpoint")
		}
		if panel.HistoryEndpoint != "" && !validRelativeEndpoint(panel.HistoryEndpoint) {
			return fmt.Errorf("integration: document panel %q history endpoint must be a same-origin relative path", panel.Key)
		}
		if panel.Mode != "" && panel.Mode != "areas" && panel.Mode != "page" {
			return fmt.Errorf("integration: document panel mode must be areas or page")
		}
		if panel.Group != "" && (!validIntegrationKey(panel.Group) || (panel.GroupLabel != "" && !validIntegrationLabel(panel.GroupLabel))) {
			return fmt.Errorf("integration: document panel group needs a valid key and label")
		}
		if panel.GroupIcon != "" && !validIntegrationKey(panel.GroupIcon) {
			return fmt.Errorf("integration: document panel group icon is invalid")
		}
	}
	for _, tool := range in.ImageTools {
		if !validIntegrationKey(tool.Key) || !validIntegrationLabel(tool.Label) || !validRelativeEndpoint(tool.ActionEndpoint) {
			return fmt.Errorf("integration: image tool needs a valid key, label and same-origin endpoint")
		}
		if len(tool.Presets) > 16 {
			return fmt.Errorf("integration: image tool %q has too many presets", tool.Key)
		}
		for _, preset := range tool.Presets {
			if !validIntegrationKey(preset.Key) || !validIntegrationLabel(preset.Label) {
				return fmt.Errorf("integration: image tool %q preset needs a valid key and label", tool.Key)
			}
		}
	}
	for _, tool := range in.AssetTextTools {
		if !validIntegrationKey(tool.Key) || !validIntegrationLabel(tool.Label) || !validRelativeEndpoint(tool.ActionEndpoint) {
			return fmt.Errorf("integration: asset text tool needs a valid key, label and same-origin endpoint")
		}
	}
	for _, widget := range in.FieldWidgets {
		if !validIntegrationKey(widget.FieldType) || !integrationFieldWidgets[widget.Widget] {
			return fmt.Errorf("integration: field widget needs a valid field_type and an allowed widget kind")
		}
	}
	return nil
}

// validPermissionExpr accepts "" or keys like "ai.images", optionally
// several alternatives separated by "|".
func validPermissionExpr(expr string) bool {
	if expr == "" {
		return true
	}
	parts := strings.Split(expr, "|")
	if len(parts) > 8 {
		return false
	}
	for _, part := range parts {
		if !validIntegrationKey(strings.ReplaceAll(part, ".", "-")) {
			return false
		}
	}
	return true
}

// permissions lists the Permission value of every declaration.
func (in Integration) permissions() []string {
	var list []string
	for _, tab := range in.Tabs {
		list = append(list, tab.Permission)
	}
	for _, nav := range in.Nav {
		list = append(list, nav.Permission)
	}
	for _, action := range append(append([]ElementActionSpec(nil), in.ContextMenus...), in.EditorActions...) {
		list = append(list, action.Permission)
	}
	for _, action := range in.WysiwygActions {
		list = append(list, action.Permission)
	}
	for _, panel := range in.DocumentPanels {
		list = append(list, panel.Permission)
	}
	for _, tool := range in.ImageTools {
		list = append(list, tool.Permission)
	}
	for _, tool := range in.AssetTextTools {
		list = append(list, tool.Permission)
	}
	return list
}

// ForUser returns the declaration as one user sees it: entries whose
// Permission the user lacks (has reports false) are dropped. The host
// renders the studio module per request from this, so a user never
// receives buttons or panels of functions they may not use.
func (in Integration) ForUser(has func(string) bool) Integration {
	allowed := func(permission string) bool { return core.PermissionExprAllows(permission, has) }
	out := Integration{FieldWidgets: in.FieldWidgets}
	for _, tab := range in.Tabs {
		if allowed(tab.Permission) {
			out.Tabs = append(out.Tabs, tab)
		}
	}
	for _, nav := range in.Nav {
		if allowed(nav.Permission) {
			out.Nav = append(out.Nav, nav)
		}
	}
	for _, action := range in.ContextMenus {
		if allowed(action.Permission) {
			out.ContextMenus = append(out.ContextMenus, action)
		}
	}
	for _, action := range in.EditorActions {
		if allowed(action.Permission) {
			out.EditorActions = append(out.EditorActions, action)
		}
	}
	for _, action := range in.WysiwygActions {
		if allowed(action.Permission) {
			out.WysiwygActions = append(out.WysiwygActions, action)
		}
	}
	for _, panel := range in.DocumentPanels {
		if allowed(panel.Permission) {
			out.DocumentPanels = append(out.DocumentPanels, panel)
		}
	}
	for _, tool := range in.ImageTools {
		if allowed(tool.Permission) {
			out.ImageTools = append(out.ImageTools, tool)
		}
	}
	for _, tool := range in.AssetTextTools {
		if allowed(tool.Permission) {
			out.AssetTextTools = append(out.AssetTextTools, tool)
		}
	}
	return out
}

// SanitizeIntegrationHTML runs a bundle-returned WYSIWYG replacement
// through the same allowlist sanitizer as user rich text before the
// studio inserts it into the editor. Bundle answers never reach the
// DOM unsanitized (scripts, handlers and unsafe URLs are stripped
// server-side, where the bundle cannot bypass it).
func SanitizeIntegrationHTML(raw string) string {
	return htmlsan.Sanitize(raw)
}

// StudioModuleJS renders the declarative integration as the bundle's
// native studio module (init(sdk)). Generated code is stable and
// minimal: it only calls sdk registration + fetch helpers defined
// here, so every bundle behaves identically and stays debuggable.
//
// Security: the bundle key is validated as a plain identifier and
// the payload is JSON-encoded with HTML-sensitive characters escaped
// (see jsonHTMLEscape), so a declaration can never break out of the
// script context (no `</script>`, no line-terminator injection).
// Endpoints were validated to stay inside the plugin prefix; the
// generated fetches are same-origin POSTs carrying the studio
// session cookie and the CSRF token — the plugin guard (session,
// password stamp, CSRF, manifest permissions) still applies to
// every bundle endpoint.
func StudioModuleJS(key string, in Integration) string {
	if !validIntegrationKey(key) {
		return "// invalid integration: invalid bundle key\n"
	}
	if err := in.Validate(); err != nil {
		return "// invalid integration: " + strings.ReplaceAll(err.Error(), "\n", " ") + "\n"
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return "// invalid integration: " + strings.ReplaceAll(err.Error(), "\n", " ") + "\n"
	}
	var b strings.Builder
	b.WriteString("// Generated by tonkago StudioModuleJS for bundle " + key + ".\n")
	b.WriteString("const INTEGRATION_KEY = " + strconv.Quote(key) + ";\n")
	b.WriteString("// Declarative integration (integration.go): tabs/nav/context menus/\n")
	b.WriteString("// editor + wysiwyg actions/field widgets. Logic stays in the bundle.\n")
	b.WriteString("const INTEGRATION = ")
	b.WriteString(jsonHTMLEscape(payload))
	b.WriteString(";\n")
	b.WriteString(generatedModuleJS)
	return b.String()
}

// jsonHTMLEscape escapes the characters that could terminate a
// script element or a JS line: <, >, & and the JS line separators
// U+2028/U+2029. The result stays valid JSON.
func jsonHTMLEscape(payload []byte) string {
	var b strings.Builder
	for _, r := range string(payload) {
		switch r {
		case '<':
			b.WriteString("\\u003c")
		case '>':
			b.WriteString("\\u003e")
		case '&':
			b.WriteString("\\u0026")
		case ' ':
			b.WriteString("\\u2028")
		case ' ':
			b.WriteString("\\u2029")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const generatedModuleJS = `
function base() {
  return "/admin/plugins/" + INTEGRATION_KEY;
}
async function csrf() {
  try {
    const res = await fetch("/admin/api/v1/auth/me", { credentials: "same-origin" });
    const body = await res.json();
    return body.csrf_token || body.csrfToken || "";
  } catch { return ""; }
}
function toastText(sdk, value, kind) {
  // Bundle text is always shown as plain text (never HTML) and
  // bounded, so a compromised bundle answer cannot inject markup
  // into the studio or flood it with huge messages.
  const raw = typeof value === "string" ? value : "";
  const text = raw.slice(0, 300).replace(/[<>"'&]/g, "");
  sdk.toast(text || "OK", kind);
}
async function postJSON(path, payload, progress) {
  const token = await csrf();
  const res = await fetch(base() + path, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", ...(progress ? { Accept: "application/x-ndjson" } : {}), ...(token ? { "X-CSRF-Token": token } : {}) },
    body: JSON.stringify(payload),
  });
  if (progress && res.ok && res.body && (res.headers.get("content-type") || "").includes("application/x-ndjson")) {
    const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
    let pending = "";
    while (true) {
      const chunk = await reader.read();
      pending += chunk.value || "";
      const lines = pending.split(String.fromCharCode(10));
      pending = lines.pop();
      for (const line of lines) {
        if (!line.trim()) continue;
        const update = JSON.parse(line);
        if (update.error || update.message) return update;
        progress.update(update);
      }
      if (chunk.done) throw new Error("Incomplete response");
    }
  }
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const message = typeof body.message === "string" ? body.message
      : typeof body.error === "string" ? body.error
      : ("HTTP " + res.status);
    throw new Error(message.slice(0, 300));
  }
  return body;
}
async function runElementAction(sdk, action, kind, node) {
  const payload = {kind: node.type || kind, id: node.id, key: node.key, path: node.path, type: node.type};
  if (action.target_language) {
    const selection = await sdk.chooseDocumentLanguage(node.id, action.label, action.translation_tree);
    if (!selection) return;
    Object.assign(payload, selection);
  }
  const progress = action.target_language ? sdk.actionProgress(action.label + " → " + payload.language, payload.path) : null;
  try {
    const res = await postJSON(action.action_endpoint, payload, progress);
    if (res.changed) sdk.refreshTrees();
    const message = res.message || res.error || action.label;
    if (progress) progress.finish(message, !!res.error);
    toastText(sdk, message, res.error ? "error" : "success");
  } catch (error) {
    if (progress) progress.finish(String(error.message || error), true);
    throw error;
  }
}
function kindOf(spec) { return spec.kind || (spec.only_kinds && spec.only_kinds[0]) || ""; }
export function init(sdk) {
  const h = sdk.h;
  for (const tab of INTEGRATION.tabs || []) {
    sdk.registerTab({
      kind: tab.kind,
      title: tab.title,
      render() {
        return h("iframe", {
          src: base() + tab.route,
          title: tab.title,
          style: { width: "100%", height: "100%", minHeight: "70vh", border: 0, background: "#fff" },
        });
      },
    });
  }
  for (const nav of INTEGRATION.nav || []) {
    const entry = { key: nav.key, label: nav.label, parent: nav.parent || "extensions" };
    if (nav.icon) entry.icon = nav.icon;
    if (nav.sidebar) entry.sidebar = true;
    if (nav.replaces_plugin) entry.replacesPlugin = nav.replaces_plugin;
    if (nav.module) entry.module = nav.module;
    else if (nav.route) entry.module = ""; // route-only entries use manifest nav
    if (entry.module) sdk.registerNav(entry);
  }
  for (const action of INTEGRATION.context_menus || []) {
    const kinds = action.only_kinds && action.only_kinds.length
      ? action.only_kinds
      : (action.kind ? [action.kind] : ["document", "object", "asset"]);
    for (const kind of kinds) {
      sdk.registerContextMenu({
        kind,
        label: action.label,
        action(node) {
          return runElementAction(sdk, action, kind, node)
            .catch((err) => toastText(sdk, String(err.message || err), "error"));
        },
      });
    }
  }
  for (const action of INTEGRATION.editor_actions || []) {
    const kinds = action.only_kinds && action.only_kinds.length
      ? action.only_kinds
      : (action.kind ? [action.kind] : ["document", "object"]);
    for (const kind of kinds) {
      sdk.registerEditorAction({
        kind,
        key: action.key,
        label: action.label,
        icon: action.icon,
        action(node) {
          return runElementAction(sdk, action, kind, node)
            .catch((err) => toastText(sdk, String(err.message || err), "error"));
        },
      });
    }
  }
  for (const panel of INTEGRATION.document_panels || []) {
    sdk.registerDocumentPanel({
      key: panel.key,
      label: panel.label,
      icon: panel.icon || "auto_awesome",
      description: panel.description || "",
      placeholder: panel.placeholder || "",
      mode: panel.mode === "page" ? "page" : "areas",
      permission: panel.permission || "",
      group: panel.group || "",
      groupLabel: panel.group_label || "",
      groupIcon: panel.group_icon || "",
      send(payload) { return postJSON(panel.action_endpoint, payload); },
      history: panel.history_endpoint
        ? (id) => fetch(base() + panel.history_endpoint + "?id=" + encodeURIComponent(id), { credentials: "same-origin" })
          .then((res) => (res.ok ? res.json() : { messages: [] }))
        : undefined,
    });
  }
  for (const tool of INTEGRATION.image_tools || []) {
    if (typeof sdk.registerImageTool !== "function") break;
    sdk.registerImageTool({
      key: tool.key,
      label: tool.label,
      icon: tool.icon || "auto_awesome",
      description: tool.description || "",
      placeholder: tool.placeholder || "",
      permission: tool.permission || "",
      presets: (tool.presets || []).map((preset) => ({
        key: preset.key, label: preset.label, icon: preset.icon || "", needsMask: !!preset.needs_mask,
      })),
      send(payload) {
        return postJSON(tool.action_endpoint, payload).then((res) => {
          // Previews load only from the bundle's own plugin prefix.
          const url = typeof res.preview_url === "string" ? res.preview_url : "";
          const safe = url.startsWith(base() + "/") && !url.includes("..") && !url.includes("//", 1) ? url : "";
          return { ...res, preview_url: safe };
        });
      },
    });
  }
  for (const tool of INTEGRATION.asset_text_tools || []) {
    if (typeof sdk.registerAssetTextTool !== "function") break;
    sdk.registerAssetTextTool({
      key: tool.key,
      label: tool.label,
      icon: tool.icon || "auto_awesome",
      description: tool.description || "",
      permission: tool.permission || "",
      send(payload) { return postJSON(tool.action_endpoint, payload); },
    });
  }
  for (const action of INTEGRATION.wysiwyg_actions || []) {
    sdk.registerWysiwygAction({
      key: action.key,
      label: action.label,
      icon: action.icon || "auto_awesome",
      run(input) {
        return postJSON(action.action_endpoint, input).then((res) => res.text);
      },
    });
  }
  const widgets = {
    select(field, value, onChange) {
      const options = [""].concat((field && field.options) || []);
      return h("select", { value: value ?? "", onChange: (e) => onChange(e.target.value) },
        options.map((option) => h("option", { key: option, value: option }, option || "–")));
    },
    text(field, value, onChange) {
      return h("input", { type: "text", value: value ?? "", onChange: (e) => onChange(e.target.value) });
    },
    textarea(field, value, onChange) {
      return h("textarea", { value: value ?? "", onChange: (e) => onChange(e.target.value) });
    },
    checkbox(field, value, onChange) {
      return h("input", { type: "checkbox", checked: value === "true" || value === true, onChange: (e) => onChange(e.target.checked ? "true" : "") });
    },
    number(field, value, onChange) {
      return h("input", { type: "number", value: value ?? "", onChange: (e) => onChange(e.target.value) });
    },
  };
  for (const spec of INTEGRATION.field_widgets || []) {
    const widget = widgets[spec.widget];
    if (widget) sdk.registerFieldWidget(spec.field_type, widget);
  }
}
`
