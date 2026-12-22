# Integrating a bundle with Studio

Use `tonkago.Integration` to add tabs, menus, actions and widgets. The host generates a Studio module from the declaration. Multiple bundles can register independent contributions in the same installation. Start with the [bundle guide](bundles.md) for registration and host access.

## Table of contents

1. [Overview](#1-overview)
2. [Quick start](#2-quick-start)
3. [The `Integration` declaration](#3-the-integration-declaration)
4. [Endpoint contract](#4-endpoint-contract)
5. [Complete example](#5-complete-example)
6. [Security](#6-security)
7. [When to use a native Studio module](#7-when-to-use-a-native-studio-module)
8. [Checklist for bundle authors](#8-checklist-for-bundle-authors)

## 1. Overview

A bundle implements the optional interface `tonkago.IntegrationProvider`:

```go
type IntegrationProvider interface {
    Integration() tonkago.Integration
}
```

At startup, the host calls `Integration.Validate` and generates a module at `/admin/plugins/<key>/integration-module.js`. The plugin guard checks the session, password stamp and manifest permissions. Write requests require CSRF validation. Studio loads the generated module and registers its contributions in the following areas.

| Area | Where in the Studio |
|---|---|
| `Tabs` | Workspace tabs that embed bundle pages in iframes |
| `Nav` | Navigation under "Extensions", optional icon-rail |
| `ContextMenus` | Right-click menus of document/object/asset trees |
| `EditorActions` | Footer buttons in the document/object editor (“More” area) |
| `WysiwygActions` | Buttons in the rich text bar (object and document editor) |
| `FieldWidgets` | Editor widget for its own field type |
| `DocumentPanels` | Prompt panel in the right sidebar of the page editor (e.g. “AI page builder”) |
| `ImageTools` | Tool in the bar of the image editor (assets → edit), e.g. “AI” image editing |
| `AssetTextTools` | Button in the metadata of an image that suggests texts and tags |

**Document panels** appear in the sidebar for pages and snippets. Before a run, Studio saves the current editor state as a private draft without creating a version. For each selected area it sends `POST <ActionEndpoint>` with `{id, prompt, area, language, run, areas: [{name, allowed, limit}], bricks: [{key, label, description, fields}], history}`. All areas in one request share a run ID. Fields include asset lists (`type: "assetlist"`) and the permitted `asset_types`.

Read and update the draft through `bundle.DocumentDraftHost` (`DraftEditables` and `SaveDraftEditables`). Return `{message, changed}`. If `changed` is true, Studio imports the area as an unsaved edit. The editor can undo the last run before saving or publishing a version.

Set `HistoryEndpoint` to persist panel history. When the panel opens, it calls `GET <HistoryEndpoint>?id=<document>`. Return `{messages: [{role, text, user, at, proposal}]}` in chronological order. Use `user`, `assistant` or `error` for `role`. The bundle stores the history and checks the caller's permission to view the document.

**ImageTools:** The studio shows the tool as a button next to turning and mirroring.

1. A click opens a prompt bar above the image with the quick actions (`Presets`, key and label; the prompt is known only by the bundle) and a brush.
2. “Create Preview” sends `POST <ActionEndpoint>` with `{action:"generate", asset_id, prompt, preset, mask, token}`.
   - `mask` is a PNG as data URL, painted pixels are opaque.
   - `token` continues with an existing preview. `{token, preview_url, width, height, message}`.
3. The preview replaces the image in the same canvas, and the generated module only loads `preview_url` from the plugin path of the bundle.
4. `{action:"apply", asset_id, token}` saves the preview as a new version, `{action:"discard", asset_id, token}` discards it.

Reading and saving runs over `bundle.ImageAssetHost` (see `docs/bundles.md`). `Permission` hides the tool for users without this right.

**AssetTextTools:** The studio shows the tool in the metadata of an image.

1. A click sends `POST <ActionEndpoint>` with `{asset_id, tags: [{id, name}]}`. `tags` holds the tags that the user may list and is empty otherwise. `name` includes the parent tags.
2. The answer is `{texts: {<language>: {alt, title, description}}, tags: [id]}`.
3. The user chooses suggestions in a dialog. Texts go into the form and are saved with it. Chosen tags are assigned with the rights of the user. The studio ignores unknown languages, fields and tags.

The bundle reads the image through `bundle.ImageAssetHost`, which checks the view right.

`Mode: "page"` sends an order for the whole page (without a range loop and without saving before). The answer may contain a suggestion: `{message, changed, proposal: {id, status, blocked, review: {ok, findings}, files: [{path, change, added, removed, diff}]}}`. The studio shows the files with diff, the check result and the Take/Down buttons, after the Take undo. These buttons send `{id, action: "apply"|"discard"|"undo", proposal}` to the same endpoint. `Permission` hides the panel for users without this global right (the endpoint checks itself). Example: "Theme & Bricks with AI" in the AI bundle, which writes only theme files via `bundle.ProjectFilesHost` (see docs/bundles.md). A file with `download: true` and `content` is not written; the studio displays a download button (e.g. Go controller built in by a developer).
Such files, missing the Take button.

**Groups:** Panels with the same `Group` appear as a section (`GroupLabel`, `GroupIcon`) with switch; `Label` then names the mode. Each panel remains mounted with its own history. If a user sees only one panel of the group, the switch is omitted.

If you need a full Custom-React (own forms, diagrams), you also have a handwritten native Studio module (`BundleManifest.StudioModule`, SDK `registerTab`, etc.) — a declared `StudioModule` path always wins; the generated declaration only fills gaps (section 7).

## 2. Quick start

**Step 1 — Declare** (in your bundle package):

```go
func (b *Bundle) Integration() tonkago.Integration {
    return tonkago.Integration{
        ContextMenus: []tonkago.ElementActionSpec{{
            Key: "translate-page", Label: "Translate page",
            Icon: "translate",
            OnlyKinds: []string{tonkago.IntegrationKindDocument},
            ActionEndpoint: "/actions/translate-page",
        }},
    }
}
```

**Step 2 — Endpoint in the admin handler** (full path, see routing in [bundles.md](bundles.md)):

```go
mux.HandleFunc("POST /admin/plugins/<key>/actions/translate-page", b.translatePage)
```

**Step 3 — Build Binary, Reload Studio.** The entry appears in the right-click menu of the documents; one click POSTet to your endpoint.

## 3. The `Integration` declaration

```go
type Integration struct {
    Tabs           []TabSpec             `json:"tabs,omitempty"`
    Nav            []NavSpec             `json:"nav,omitempty"`
    ContextMenus   []ElementActionSpec   `json:"context_menus,omitempty"`
    EditorActions  []ElementActionSpec   `json:"editor_actions,omitempty"`
    WysiwygActions []WysiwygActionSpec   `json:"wysiwyg_actions,omitempty"`
    FieldWidgets   []FieldWidgetSpec     `json:"field_widgets,omitempty"`
    DocumentPanels []DocumentPanelSpec   `json:"document_panels,omitempty"`
    ImageTools     []ImageToolSpec       `json:"image_tools,omitempty"`
    AssetTextTools []AssetTextToolSpec   `json:"asset_text_tools,omitempty"`
}
```

### 3.1 Tabs

`TabSpec{Kind, Title, Route, Icon}` — `Kind` is the unique registry key (identifier only), `Route` is a relative path under your plugin prefix (e.g. `"/translate"`), rendering your admin page as an iframe in the Studio interface.

### 3.2 Navigation

`NavSpec{Key, Label, Icon, Module, Route, Parent, Sidebar}`. `Module` It refers to a tab-`Kind` And open it up. `Route` (without) `Module`) points to a bundle page. `Parent` Grouped (usually) `"extensions"`), `Sidebar: true` shows an additional button in the left icon rail.

### 3.3 Context menus & editor actions

`ElementActionSpec{Key, Label, Icon, Kind, OnlyKinds, ActionEndpoint}`. `OnlyKinds` restricts to `"document"`, `"object"` and/or `"asset"` (`tonkago.IntegrationKindDocument`, etc.); blank = all matching docking points. Keys must be unique per bundle. The same action may appear in both lists (e.g. context menu *and * editor button) — then the host does not deduplicate, both entries lead to the same endpoint.

### 3.4 WYSIWYG actions

`WysiwygActionSpec{Key, Label, Icon, ActionEndpoint}` — Shared rich text buttons, see contract in section 4.3.

### 3.5 Field widgets

`FieldWidgetSpec{FieldType, Widget}` selects a declarative widget for a field type: `select` (options from the field definition), `text`, `textarea`, `checkbox`, `number`; only this closed set is allowed; declare for own field types combined with `FieldTypeProvider`; rich custom widgets are reserved for the native module.

## 4. Endpoint contract

All actions run as **POST** requests to `/admin/plugins/<key><ActionEndpoint>` — **same-origin** with session cookie and `X-CSRF-Token` (the generated module fetches the token from) `/auth/me`The plugin guard checks session before each call, password stamp (password change cancels old sessions), CSRF In the constant-time comparison and the manifest permissions. **None** My own Auth.

### 4.1 Context menu / editor action

Question (JSON):

```json
{ "kind": "document", "id": 239, "key": "ca-token", "path": "/login/ca-token", "type": "page" }
```

Answer (JSON, optional):

```json
{ "message": "Page translated into English." }
```

- `message` is shown as a toast — **pure text**, shortened to 300 characters, HTML characters removed.
- Error: HTTP status ≥ 400 with `{ "message": "…" }` or `{ "error": "…" }` → Error toast.
- Body limit of the plugin pipeline applies; large payloads belong behind its own process endpoint with streaming.

### 4.2 Check rights in the bundle

The logged-in Studio user is behind the endpoint; additionally check with `bundle.Host.Can(ctx, access, kind, path, right)` (`"view"`, `"save"`, `"publish"` ...) before you intervene in read/write. The generated module does not know your permissions — enforcement remains a server task (your handler or host API scope).

### 4.3 WYSIWYG action

Question:

```json
{ "text": "<gesamter Feld-HTML>", "selection": "<markierter HTML-Ausschnitt>", "field": "beschreibung" }
```

Answer:

```json
{ "text": "<Replacement HTML for the selection>" }
```

- The return runs before being pasted by the server-side allowlist sanitizer (`tonkago.SanitizeIntegrationHTML`): tags/attributes of a rich text bar remain, scripts, event handlers (`onclick` ...) and insecure URL schemes (`javascript:`, `data:`) are removed — even if your bundle delivers them.
- A maximum of 200,000 characters; above that, the text remains unchanged and the studio shows an error note.
- Delivered consciously **None** Scripts, iframes or inline styles with URLs.

## 5. Complete example

An AI Helper bundle with four tabs, context menus, editor and WYSIWYG actions:

```go
package kihelfer

import (
    "encoding/json"
    "net/http"

    "github.com/TonkaGo/TonkaGoCore"
    "github.com/TonkaGo/TonkaGoCore/bundle"
)

type Bundle struct {
    host bundle.Host
}

func (b *Bundle) BindHost(host bundle.Host) { b.host = host }

func (b *Bundle) Manifest() tonkago.BundleManifest {
    return tonkago.BundleManifest{
        Key: "ki", Name: "KI-Helfer", Version: "1.0.0",
        Permissions: []string{"ki.manage"},
        // no StudioModules: the declaration below generates it
    }
}

func (b *Bundle) Integration() tonkago.Integration {
    return tonkago.Integration{
        Tabs: []tonkago.TabSpec{
            {Kind: "ki-translate", Title: "Translation", Route: "/translate", Icon: "translate"},
            {Kind: "ki-check", Title: "Website check", Route: "/check", Icon: "fact_check"},
        },
        Nav: []tonkago.NavSpec{
            {Key: "ki-translate", Label: "AI translation", Icon: "translate", Module: "ki-translate", Parent: "extensions", Sidebar: true},
            {Key: "ki-check", Label: "AI check", Icon: "fact_check", Module: "ki-check", Parent: "extensions"},
        },
        ContextMenus: []tonkago.ElementActionSpec{
            {Key: "translate-page", Label: "Translate page with AI", Icon: "translate",
                OnlyKinds: []string{tonkago.IntegrationKindDocument}, ActionEndpoint: "/actions/translate-page"},
            {Key: "check-page", Label: "Check page with AI", Icon: "fact_check",
                OnlyKinds: []string{tonkago.IntegrationKindDocument}, ActionEndpoint: "/actions/check-page"},
        },
        EditorActions: []tonkago.ElementActionSpec{
            {Key: "translate-page", Label: "Translate page with AI", Icon: "translate",
                OnlyKinds: []string{tonkago.IntegrationKindDocument}, ActionEndpoint: "/actions/translate-page"},
        },
        WysiwygActions: []tonkago.WysiwygActionSpec{
            {Key: "rewrite", Label: "Rewrite", Icon: "auto_awesome", ActionEndpoint: "/actions/rewrite"},
            {Key: "correct", Label: "Correct", Icon: "spellcheck", ActionEndpoint: "/actions/correct"},
        },
    }
}

func (b *Bundle) AdminHandler() http.Handler {
    mux := http.NewServeMux()
    mux.HandleFunc("GET /admin/plugins/ki/translate", b.page)
    mux.HandleFunc("GET /admin/plugins/ki/check", b.page)
    mux.HandleFunc("POST /admin/plugins/ki/actions/translate-page", b.translatePage)
    mux.HandleFunc("POST /admin/plugins/ki/actions/check-page", b.checkPage)
    mux.HandleFunc("POST /admin/plugins/ki/actions/rewrite", b.rewriteText)
    mux.HandleFunc("POST /admin/plugins/ki/actions/correct", b.rewriteText)
    return mux
}

type elementRequest struct {
    Kind string `json:"kind"`
    ID   int64  `json:"id"`
    Key  string `json:"key"`
    Path string `json:"path"`
    Type string `json:"type"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    _ = json.NewEncoder(w).Encode(payload)
}

// translatePage uses the host API (right-scoped) and your
// Our own translation service.
func (b *Bundle) translatePage(w http.ResponseWriter, r *http.Request) {
    var req elementRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
        writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Invalid request."})
        return
    }
    // The host has session + CSRF + manifest permissions before this
    // For finer rights you build the
    // Access from the user context of your bundle (never off)
    // Client input) and checks it before writing:
    access := b.accessOf(r) // your session identity -> bundle.Access
    if ok, _ := b.host.Can(r.Context(), access, bundle.KindDocument, req.Path, bundle.RightSave); !ok {
        writeJSON(w, http.StatusForbidden, map[string]any{"message": "You do not have permission to save."})
        return
    }
    // ... here your logic (e.g. translating, writing draft) ...
    writeJSON(w, http.StatusOK, map[string]any{"message": "Page translated."})
}

func (b *Bundle) checkPage(w http.ResponseWriter, r *http.Request) {
    // Test logic, return the result as a message.
    writeJSON(w, http.StatusOK, map[string]any{"message": "Check complete. No errors found."})
}

func (b *Bundle) rewriteText(w http.ResponseWriter, r *http.Request) {
    var req struct {
        Text      string `json:"text"`
        Selection string `json:"selection"`
        Field     string `json:"field"`
    }
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Invalid request."})
        return
    }
    // Apply your text transformation to req.Selection and as
    // Return HTML (will be sanitized on the server side).
    writeJSON(w, http.StatusOK, map[string]any{"text": req.Selection})
}
```

## 6. Security

The interface is built in such a way that a bundle cannot misuse the studio and its data – even accidentally:

### 6.1 Existing plugin guard (applies to each endpoint)

- **Session + Password Stamp:** Only logged-in users; Password change immediately cancels old sessions.
- **CSRF:** Every writing method requires `X-CSRF-Token` (constant-time comparison) and the generated module automatically sends it along.
- The handler receives the [manifest's site restrictions](bundles.md#site-checks-in-third-party-bundles)
  through the request identity. Each site must satisfy all required permissions
  and at least one declared alternative when alternatives are present.
  Check the specific action in the handler, including on bundle-owned records.
- Plugin responses default to `Cache-Control: no-store` because their
  contents may depend on the current user's roles and site permissions.
- **`frame-ancestors 'self'`** on plugin pages: no embedding in foreign pages.

### 6.2 Validation of the declaration (`Integration.Validate`)

The host validates on launch and refuses to start on breaches (no silent ignoring):

- **Keys** (`Kind`, `Key`, `Module`, `FieldType`): only `[A-Za-z0-9._-]{1,64}`, unique per bundle.
- **Endpoints & Routes:** only same-origin relative paths with leading `/`, no schemes (`https://`, `javascript:`), not `//host`, no fragment (`#`)No backslash, no `..`, no control characters, max. 256 characters. **not** Redirect to third-party hosts (no cookie/session drain to third parties).
- **Labels:** limited plain text (UTF-8, ≤ 120 characters, no control characters). The studio renders them as text, never as HTML.
- **Element Kids:** only `document/object/asset`.
- **Field widgets:** Closed set (`select/text/textarea/checkbox/number`).

### 6.3 Generated client code

- The bundle key is validated as an identifier; the payload is JSON-encoded with HTML escaping (`<`, `>`, `&`, U+2028/29) — no breakout from the script context (`</script>` injections are impossible).
- Toast texts from bundle responses are shortened to 300 characters and cleared of HTML characters — they are displayed as text.
- Fetches are **POST same-origin** at `/admin/plugins/<key><endpoint>`; a declared endpoint cannot leave the studio original.

### 6.4 WYSIWYG returns

Server-side allowlist sanitizer (`htmlsan`): only rich text tags/attributes, URLs only (`http/https/mailto`, relative, fragments). Bundle responses are therefore secure even with compromised AI output; re-sanitization is carried out anyway during storage.

### 6.5 What bundles must not do

- Do not import core internals (`internal/store`, `internal/service`, `internal/admin`); only `bundle.Host` (right-scoped, validated writing paths).
- No own authenticity (login methods are core responsibility); identity comes from the host session, rights via `bundle.Host.Can`.
- No secrets in the code (API keys only via Env or encrypted provider configuration of the bundle).
- No foreign redirects/origins from declared paths; no HTML output from action responses (only `message`/`text` according to contract).

### 6.6 Studio loader

The Studio imports bundle modules only if the declared path passes validation (same-origin in the plugin prefix). A faulty module is skipped and logged — it cannot block the Studio.

## 7. When to use a native Studio module

The declaration covers the standard cases. A separate module JS (`BundleManifest.StudioModule`) is useful if you

- builds own, complex interfaces in the studio without iframe (forms, maps, editors with `sdk.h`/`sdk.render`),
- field widgets registered with their own logic (`sdk.registerFieldWidget` with JS function instead of declaration),
- must read/control contexts that the declaration does not know.

Both can be combined: as soon as `StudioModule` is set, it wins; the declaration is then **not** additionally generated. rule of thumb: declaration first, native module only if real need.

## 8. Checklist for bundle authors

1. Declare `Integration()` with tabs/nav/actions; key unique, endpoints relative to (`/actions/...`).
2. Register endpoints in the admin handler with **ful path** and check `bundle.Host.Can` for `view/save/publish`.
3. Answers exactly by contract: `{message}` or `{text}` — no HTML in `message`, no script in `text`.
4. No secrets in the code; keys per Env/Config of the bundle.
5. Validation on startup must go through (`go run` or Binary does not start otherwise).
6. Tests: Endpoint without right → 403; invalid endpoint / attempt of foreign origin → Start error; WYSIWYG return with `javascript:` → sanitized.
7. Document of the bundle: Describe docking points, required permissions and endpoint behavior.

## Testing site boundaries

With `TEST_DATABASE_URL` pointing to a disposable PostgreSQL test database,
run `go test -count=1 -run TestBundleSiteSelectionRespectsWorkspaces ./internal/bundlehost`.
The test checks access to nested sites with overlapping paths, independent
view and save rights, mixed-site batches and revoked feature permissions.
The regular database CI job includes this test. For real bundle handlers
see [the TonkaGoDev integration suite](https://github.com/TonkaGo/TonkaGoDev#role-and-multisite-integration-test).

## Localizing Studio errors

Use the authenticated request in a Studio handler. Declare English messages
in the bundle label catalog alongside the UI labels. Keep HTTP status codes,
JSON field names and machine-readable error codes stable.

```go
t := bundle.Translator(r)
message := i18n.Format(t("Row {row}: {reason}."), map[string]any{
    "row": index + 1,
    "reason": t("Name missing or too long."),
})
http.Error(w, message, http.StatusBadRequest)
```

Import `github.com/TonkaGo/TonkaGoCore/bundle` and `github.com/TonkaGo/TonkaGoCore/i18n`.
Translate a stable message before inserting runtime values. Keep the same
placeholder names in every language. Only include details safe for the caller.
Without a Studio translator the English source text is returned.

For bundles using `translations/studio.json` the four translations follow
German, French, Italian and Spanish order. After rebuilding, run
`tonkago translations install` to add missing keys and preserve edits.
Studio stores these under `bundle.<bundle key>.<English message>`. Public
site translations remain separate.

### Handling technical failures

Treat errors from storage, external providers and mail servers as internal
diagnostics. Select a known catalog label for the caller. Never interpolate
raw error strings into translated messages. Preserve the existing HTTP status,
response fields and retry semantics. In particular, an unknown delivery
outcome does not mean that sending failed.

Apply the same rule to stored errors when reading history and to partial
failures in otherwise successful responses. Log the operation and error type
on the server. Avoid credentials, request bodies and URLs with tokens.
Test with a simulated failure containing a unique private value and check
that the serialized response omits it.

## Protecting stored credentials

Import `github.com/TonkaGo/TonkaGoCore/bundle/secret` for encrypted database fields.
Give each bundle its own stable, random 32-byte key, supplied by the deployment
secret store. All instances of that bundle need the same key. Keep a separate
protected backup. Do not put the key in database settings or version control.

- `secret.Seal(key, value)` returns a versioned AES-256-GCM envelope for a non-empty value.
- `secret.Open(key, envelope)` verifies and decrypts the envelope. Stop on error.
- Empty strings represent absent credentials. `secret.IsSealed` only checks
  the format marker. Always authenticate with `Open` before using stored data.

Expose a presence flag to Studio. Never return plaintext or encrypted values.
Keep migration policy in the owning bundle. Validate existing credentials
before any upgrade and protect concurrent updates. Deploy the matching Core
before building bundles that import this package.

## Outbound HTTP requests

Use `github.com/TonkaGo/TonkaGoCore/bundle/outbound` for HTTP integrations.
Choose the client according to who controls the destination.

- For anonymous public media, use `outbound.PublicClient(30*time.Second)`.
  It dials directly, checks resolved addresses and rejects private targets.
  Anonymous GET and HEAD requests can follow public redirects without
  forwarding arbitrary headers. Validate the initial URL and reject embedded
  credentials. Limit response size and close response bodies.
- For a trusted service configured by an operator, set
  `CheckRedirect: outbound.SameOriginRedirect` on a dedicated `http.Client`.
  This is the policy used by OpenSearch and CAPTCHA verification.
  It compares scheme, host and effective port and does not restrict the
  initial address. Never derive that address from a public request.
- Use `outbound.SameOrigin` to compare an expanded URL with its configured
  origin. Keep access, site and role checks in the calling bundle.
  Reject redirects entirely for signed media library requests.

All policies are opt-in for external bundles. Direct clients and third-party
libraries retain their own network behaviour.

## Language-aware editor actions

Set `ElementActionSpec.TargetLanguage` on a document action to request a
configured active language in Studio. Set `TranslationTree` for the source
and destination pickers. The request contains `id`, `language` and optionally
`target_id`. Recheck all three on the server. The menu declaration does
not grant permission. Use the request access with the optional
`bundle.DocumentTranslationHost` for linked drafts. Its callback transforms
working content, and its progress callback receives the completed count,
number of visible source nodes and current path.

An action can return a single JSON result or respond to
`Accept: application/x-ndjson` with newline-delimited progress records
(`done`, `total`, `path`), followed by one result (`message` or `error`,
and `changed` to refresh the tree). Do not forward raw provider responses.
