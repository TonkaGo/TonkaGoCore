# Extending TonkaGo with bundles

A bundle is a Go module compiled into a project with `tonkago.WithBundle`. [`tonkago require`](project-tool.md) does this for you. Rebuild and restart the application after changing the bundle set. A template reload only refreshes project files.

Use the public `tonkago` and `github.com/TonkaGo/TonkaGoCore/bundle` packages. See [Studio integration](bundle-integration.md) for tabs, menus, widgets and actions.

Install only trusted modules. Bundle code runs in the same process as the core. The database handle shares the core connection pool. Reserve it for the bundle's own tables and use host methods for CMS data.

## Build a first bundle

Create `extensions/greeting/greeting.go` in your project. This example
adds one read-only page with a dedicated role permission and no database
tables. Keep business logic and labels in your bundle.

```go
package greeting

import (
    "io"
    "net/http"

    tonkago "github.com/TonkaGo/TonkaGoCore"
)

type Extension struct{}

var _ tonkago.Bundle = Extension{}

func (Extension) Manifest() tonkago.BundleManifest {
    return tonkago.BundleManifest{
        Key: "greeting", Name: "Greeting", Version: "0.1.0",
        Permissions: []string{"greeting.view"},
        PermissionCatalog: []tonkago.BundlePermission{
            {Key: "greeting.view", Label: "View greetings"},
        },
        Navigation: []tonkago.BundleNavigationItem{
            {Key: "welcome", Label: "Greeting", Route: "/admin/plugins/greeting"},
        },
        Routes: []tonkago.BundleRoute{
            {Method: "GET", Path: "/admin/plugins/greeting"},
        },
    }
}

func (Extension) AdminHandler() http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/plain; charset=utf-8")
        _, _ = io.WriteString(w, "Welcome to the project.")
    })
}
```

Find the project module path on the first line of `go.mod`. In
`cmd/tonkago/main.go` import that path followed by `/extensions/greeting`.
Add `tonkago.WithBundle(greeting.Extension{})` to the existing options
passed to `tonkago.Run`. Run `go test ./...` and rebuild the project.
Open the Extensions menu with a role that has `greeting.view`.
Verify that an account without the permission cannot open the route.

To distribute the bundle independently, move this package to a repository
with its own Go module, require a compatible Core release, tag the bundle
and change the project import to its published module path. Use
[bundle translations](#translating-labels) for production text. For
site data use the authenticated request identity and check the website,
workspace and operation. A menu permission alone cannot authorize a content write.

## Registration

```go
func main() {
	if err := tonkago.Run(os.Args[1:], os.Stdout,
		tonkago.WithBundle(mybundle.Bundle()),
	); err != nil {
		os.Exit(1)
	}
}
```

## Manifest and admin routes

`BundleManifest` describes key, name, version, navigation (`parent` forms groups), routes (`/admin/plugins/<key><path>`), the class and brick whitelists, and `permissions` — global role rights (e.g. `"demo.manage"`) that every studio user needs for the plugin area.

With `Group` (e.g. `"seo"`), a navigation entry lands directly in the group of the same name on the Studio management menu. The group “Extensions” only takes entries without a valid assignment and is hidden as long as it is empty.

A navigation entry with `Sidebar: true` also appears in the Studio toolbar, which is also considered an iframe fallback if the native Studio module of the bundle cannot be loaded.

The admin handler operates behind a hard pipeline: session check, CSRF mandatory for all non-reading methods (`X-CSRF-Token`) and the manifest permissions before each call.

### Custom permission groups

A bundle with several functions can assign its rights individually (e.g. the AI bundle: translation, content, images, code ...).

- **`AnyPermissions`** requires at least one listed permission in addition to every permission in `Permissions`. Check action-specific permissions inside each endpoint.
- **`PermissionGroup` and `PermissionCatalog`:** The role editor shows the rights as a separate group (e.g. “AI”), with name and description. When storing a role, all keys from catalog, `Permissions` and `AnyPermissions` are allowed.
- **`Permission` for navigation records and integration declarations:**
  - Applies to `Tabs`, `Nav`, `ContextMenus`, `EditorActions`,
    `WysiwygActions`, `DocumentPanels`, `ImageTools` and `AssetTextTools`.
  - The entry appears only for users with this right.
    Alternatives separate `|`; one is sufficient (`"ai.images|ai.manage"`).
  - `/plugins` filters the navigation per user.
  - The host generates the Studio module per request.
    The generated module omits entries the current user cannot access.
- **Granting access to one user.** Create a role and assign it to the individual.

### Translating labels

Write manifest titles, permission labels and integration labels in English. Provide translations through `tonkago.LabelProvider`.

```go
func (b *myBundle) Labels() map[string]map[string]string {
	return map[string]map[string]string{"de": {"Providers": "Anbieter"}}
}
```

The studio displays it in the language of the user; without an entry, the English text remains. For own admin pages, the host sets the request header `X-Tonkago-Language` (for example, `de`).

`PageLabel` on a navigation entry with sub-items names its own page in the menu: The group is called "AI", its first entry "KI Studio".

The handler receives the full request path. Match routes under `/admin/plugins/<key>`, including the prefix.

## Optional interfaces

| Interface | Effects |
|---|---|
| `bundle.HostAware` | `BindHost(bundle.Host)` one time before the first trader call |
| `tonkago.LabelProvider` | Translations of the declared designations (`Labels()`, see above) |
| `tonkago.HookProvider` | Lifecycle hooks (`Hooks() []tonkago.HookRegistration`) |
| `tonkago.EventSubscriber` | Event bus subscriptions (`EventSubscriptions() []tonkago.EventSubscription`; permanent, in order, with repetition; docs/events.md) |
| `bundle.EventHost` (on host) | Send your own events (`EmitEvent(ctx, "shop.order.paid", data)`) |
| `tonkago.FieldTypeProvider` | Own object field types (`FieldTypes() []tonkago.FieldTypeSpec`) |
| `bundle.WorkerProvider` | Background worker (`Start(ctx)`/`Stop(ctx)`; start with server context, stop at shutdown) |
| `bundle.PublicRouteProvider` | Public routes under `/b/<key><path>` (without session). `Aliases` keeps old addresses under `/_tonkago/<key>/` alive, for example for links in already sent mails |
| `bundle.NewsletterProvider` | Supplies `c.Newsletter` of the Side and Brick Forms (`NewsletterSubscriber(siteID)`); without bundle it is `nil` |
| `bundle.MailHost` | Host extension for shipping to many recipients: `MailStatus`, `MailDocument` (load email document once, render per recipient) and `SendRenderedMail` (Send finished mail, optionally with) `ListUnsubscribe` and `Data` SMTP, debug redirection and mail log remain in the core; recipients, queue and tempo belong to the bundle |
| `bundle.ObjectQueryHost` | Host Extension: `EachObject` reads any number of objects pages with the rights of the caller (filter by class, IDs, status, data), `ClassDetail` provides the fields of a class |
| `bundle.SiteHost` | Host extension: `Site(id)` with domains and `BaseURL` (protocol from `TONKAGO_PUBLIC_SCHEME`) for links in mails |
| `bundle.CaptchaHost` | Host extension: `Captcha` reads the CAPTCHA of site forms without the secret key, `SaveCaptcha` stores it for users with `settings.manage` |
| `bundle.RateLimitHost` | Host extension: `AllowClient(r)` counts public calls of an IP against the form limit |
| `bundle.ClientAddressHost` | Host extension: `ClientAddress(r)` returns the address of the visitor. Use it for own limits and address rules, because `r.RemoteAddr` is the proxy behind a reverse proxy (`TONKAGO_TRUSTED_PROXIES`, docs/deployment.md) |
| `bundle.MigrationProvider` | goose migration FS, applied after the core migrations in the own version table `goose_bundle_<key>` (own number range, e.g. `930001`; numbers of the core such as `0001` are considered already applied on first start and skipped) |
| `bundle.BrickProvider` | Bricks inside the binary (`Bricks() BrickSource`). The project overrides single files in `bricks/<key>`, see [below](#bundled-bricks-and-project-overrides) |
| `bundle.TemplateFuncProvider` | Functions for templates of pages, emails and bricks (`TemplateFuncs()`), see [below](#template-functions) |
| `bundle.ProjectFilesHost` | not a provider, but a host extension: Read and write theme files (see Host API) |
| `bundle.DocumentDraftHost` | Host Extension: Read and write a user’s private editor draft, without version |
| `bundle.ImageImportHost` | Host Extension: Create an external image with copyright and source as an asset (see Host API) |
| `bundle.VideoImportHost` | Host Extension: Create an external video with copyright and source as an asset (see Host API) |
| `bundle.ImageAssetHost` | Host Extension: Read image assets for external editing and save them as a new version (see Host API) |
| `bundle.DocumentSettingsHost` | Host extension: change individual document settings (`PatchDocumentSettings`: SEO title, SEO description, navigation name and title; all other settings remain. |
| `bundle.DirectoryHost` | Host Extension: Listing users and roles (admin access only, without email) and your own user’s role IDs, such as limits per person or role |
| `bundle.PageControllerProvider` | `PageControllers() []site.Registration` supplies the controllers of the bundled page templates. Duplicate bundle pages fail at startup. A project registration for the same template or key replaces the one of the bundle. |
| `bundle.BrickControllerProvider` | `BrickControllers() map[string]site.BrickController` supplies `Action` for rendering and `Submit` for forms. Duplicate bundle keys fail at startup. Override in the project with `tonkago.WithBrickController`. |
| `bundle.NavigationFilter` | Hides declared Studio entries for now, for example those of a feature that the operator has switched off. The menu asks each time it loads. This is not a permission: check access in the handler |
| `bundle.CronJobProvider` | Recurring tasks (`CronJobs()` with `Every` or `DailyAt`); the core registers and executes them via the scheduler (see section below) |
| `tonkago.HeadProvider` | Markup for the `<head>` public pages (`HeadHTML(ctx, page)`, such as analytics snippet or verification tag); never appears in the editor preview where the layout outputs `{{ .Doc.SeoHead }}` |
| `tonkago.DashboardProvider` | Cards for the (`DashboardWidgets(ctx, userID)`) studio dashboard: declarative metrics and short lists without bundle JS; the bundle checks the rights itself, an error only hides its cards |
| `tonkago.IntegrationProvider` | Declarative Studio integration (`Integration()`): Tabs, navigation, context menus, editor/WYSIWYG actions, field widgets — the host generates the Studio module (see section below) |

**Access boundaries.** Keep authentication and sessions in the core. Use `bundle.Host.Can` for action-specific permissions. Bundles must use public interfaces for CMS operations and must keep SQL confined to their own tables.

## Database access

Use the Core host APIs for documents, objects, assets, classes, users,
mail and jobs. These methods apply the corresponding service checks.
Go restricts imports of Core internal packages. A compiled bundle still
runs as trusted application code and shares the process and database
privileges of the application.

Use `Host.DB()` only for the bundle's own tables. It shares the Core
connection pool and provides `Exec`, `Query`, `QueryRow` and `Begin`.
The Core tracks bundle migrations in `goose_bundle_<key>`. Register
background work through `CronJobProvider` or `Host.Scheduler()` so that
operators can monitor it under **Administration → Maintenance → Cron jobs**.

### Refreshing public pages after a bundle write

If your own table supplies content to a shared page, call
`bundle.InvalidatePage` with the affected CMS document ID. Validate
permissions and site membership before writing. Derive affected IDs
from your authorized records. A bundle can pass the transaction that
writes its data so rollback leaves the existing cache valid.

```go
// Inside the existing transaction, before committing.
if err := bundle.InvalidatePage(ctx, tx, documentID); err != nil {
    return err
}
```

For a write already committed, pass `host.DB()`. The next eligible request
rebuilds the page, including static HTML. Call once per affected document.
This does not publish drafts or enable caching for personal content.
The host interface is unchanged. See [HTML cache dependencies](performance.md#html-cache-dependencies).

## Host API (`bundle.Host`)

Each host method gets a `bundle.Access`. The value is **not forgeable**: a bundle cannot build it as a struct literal with a foreign user ID or admin flag.

| Source | Utilisation |
|---|---|
| `host.AccessFromRequest(r)` | in plugin handlers: the signed-in Studio user with their permissions (`bundle.ErrNoAccess` outside a plugin route) |
| `host.UserAccess(ctx, userID)` | Background work on behalf of a user, e.g. the owner of an automation; current rights from the DB, deactivated users are rejected |
| `host.SystemAccess("reason")` | real system tasks (cron, webhooks); every write operation is logged with reason |

An empty `bundle.Access{}` has no rights whatsoever. Reading calls filter for access rights. Writing calls are validated against the class definition.

- Objects: `Can`, `ListObjects` (filter incl. `CreatedSince`), `GetObject`, `CreateObject`, `UpdateObject`, `PublishObject`, `UnpublishObject`, `DeleteObject`, `EnsureFolder`
- Documents: `GetDocument`, `ListDocuments` (`DocumentFilter`: type, language, published, path prefix, search, `UpdatedSince`, pages up to 500), `DocumentEditables`, `CreateDocument`, `SaveDocumentEditables`, `PublishDocument`, `UnpublishDocument`, `UpdateDocumentSettings`, `DeleteDocument` (editables are validated and sanitized like a studio save)
- Assets: `GetAsset` (metadata, not binary data)
- `Languages` (standard language first), `Classes`
- `SendMail` (published e-mail document with `.Data` and explicit recipients; debug redirection applies)
- `DB()`: Access to the **own** bundle tables (see above)
- Background: `Scheduler()` (register jobs, read status, trigger individual runs) and `Jobs()` (current background jobs for monitoring/progress)

Each bundle receives its own host instance via `HostAware.BindHost`, so system actions in the log are assigned to the bundle.

`DeleteObject` refuses to delete referenced objects in the regular host even for system actions; forced deletion is still expressly possible in the admin.

### Theme files (`bundle.ProjectFilesHost`)

The core host also implements `bundle.ProjectFilesHost` (per Type-Assertion on the host): `ProjectFiles`, `ReadProjectFile`, `ApplyProjectFiles`Only theme files can be accessed:

| Path | File |
|---|---|
| `templates/site/layout.html` | Layout |
| `templates/site/documents/<name>.html` | Page templates |
| `templates/site/assets/<name>.css\|js` | Theme assets under `/theme-assets/`; `theme.css` and `theme.js` automatically load after the frontend build (`theme.js` only on the public side, never in the studio) |
| `bricks/<key>/brick.json\|render.html\|<name>.css\|<name>.js` | Project bricks |

Go code, configuration, email templates, core, studio and bundle files are not reachable, symlinks from the directories are rejected. A user with the right `theme.files` ("edit theme files") is required, system access is excluded. `ApplyProjectFiles` checks all changes beforehand (parse templates, load bricks), writes everything or nothing (max. 24 files, 256 KB each) and reloads templates and bricks. The content check (e.g. no network access in JS) remains a matter of the bundle. The AI bundle checks statically, has each proposal additionally evaluated by a fixed security prompt and writes only after "takeover" by the user.

### Editing image assets (`bundle.ImageAssetHost`)

For external image processing, e.g. AI image processing via `Integration.ImageTools`:

- **`ImageForEdit(ctx, access, id, maxSide)`** delivers the pixels with applied EXIF orientation and no metadata. format is PNG, the long page is maximum `maxSide` long (0 = 8192).
- **`SaveImageVersion(ctx, access, id, data)`** saves an edited image as a new version.
  - Allowed formats are PNG, JPEG, GIF, WebP and TIFF, up to 40 MB and 8192 px per page.
  - The core decodes the image and re-encodes it in the format of the asset.
    Version history.
  - Necessary are the user's storage right and an unlocked asset; system access is
    excluded.
  - Hooks (`asset × save`) and Studio Events run like an edit in the editor.

### Importing images (`bundle.ImageImportHost`)

**`ImportImage(ctx, access, bundle.ImageImport{...})`** creates an externally fetched image as an asset, with alt text, title, copyright and source (`source_url` in the asset metadata.

- The bundle loads the bytes itself and is responsible for not retrieving any internal addresses.
- Formats and boundaries are the same as in `SaveImageVersion`, and the core re-encodes the image and reduces the long page to a maximum of 4096 px.
- Missing folders are created. Necessary are `assets.upload` and the user's creation right in the folder; system access is excluded.
- The same `SourceURL` under the same name delivers the existing asset instead of a copy.

### Importing videos (`bundle.VideoImportHost`)

**`ImportVideo(ctx, access, bundle.VideoImport{...})`** creates an externally obtained video as an asset, with title, copyright and source.

- `Content` is a reader and is written directly to memory, not RAM.
- MP4 and WebM are allowed up to 100 MB. The type comes from the content, not the filename. The video is not recoded. A too large video is rejected and not cut off.
- Rights, folders and duplicate sources as with `ImportImage`.

### Importing objects (`bundle.ObjectImportHost`)

**`ImportObject(ctx, access, bundle.ObjectImport{...}, dryRun)`** creates or updates one object from an import row.

- `ID` updates that object. Without it, `Key` is created below `ParentPath`. `ObjectID` finds the id for a path.
- `Data` holds only the fields to set. A localized field takes `{"de": "…"}` and keeps its other languages. Files and objects can be given by path.
- The row is checked completely before anything is written. With `Publish`, the check includes required fields and rules.
- With `dryRun` nothing is written and no hook runs. The result tells whether the object would be created, updated or stays `unchanged`. Unchanged objects get no new version.
- `Problems` names the error codes per field when a row is refused.
- The rights of the user apply. System access is excluded, and locked fields cannot be changed.

A row below an object of the same class inherits its values when the class allows it
(`bundle.ClassDetail.AllowInheritance`). Give only the values that differ.

### Drafts and variants (`bundle.ObjectStateHost`)

`GetObject` and `EachObject` return the published data. For a variant that is only what it
stores itself; `ObjectQuery.Inherited` adds the published values of its parents, for
example for an export. Editors need the saved state,
which can be newer:

- `ObjectState(ctx, access, id)` returns one object, or nil when it is missing or hidden.
- `ChildStates(ctx, access, id)` returns the direct children of an object, for example its variants.

`Data` holds all values with the inherited ones, `Own` only what the object stores
itself, and `Inherits` tells whether it has a parent that passes on values. The view
right is needed for the object and for every object it inherits from.

`ClassDetail` lists the choices of a select field in `Options` and marks fields that
an import cannot change as `Locked`. A list that is filled from objects contains only
those that the user may view.

### CSV files

`bundle.CSVText` protects a text for a CSV file, so that no spreadsheet runs it as a
formula, also when it uses another list separator. `bundle.CSVValue` reads it back
unchanged.

### Shipping templates (`bundle.TemplateProvider`)

`Templates() fs.FS` returns page and email templates named like project
templates, for example `site/documents/shop-cart.html`. The core loads them
below the project templates: a file with the same name in the project replaces
the one of the bundle. Nothing is copied, so removing the bundle from
`cmd/tonkago/main.go` also removes its templates. Prefix the file names with the
bundle key.

### Setting up and removing data (`bundle.SchemaHost`)

A bundle with its own classes can install and remove them from its admin page:

| Call | Effect |
|---|---|
| `InstallSchema` | Creates missing classes, field collections and select lists. An existing class or collection only gets the fields it lacks, an existing select field or list the options it lacks, and `allow_inheritance` when the stored class does not set it. Changes of the operator stay. |
| `RemoveSchema` | Deletes the entries of the schema. A class that still has objects gives `bundle.ErrConflict`; delete the objects first. |
| `DocumentLinkHost.LinkTranslation` | Joins two pages as language versions. |
| `TranslationHost.RegisterTranslations` | Adds missing texts for visitors to the translation domain named like the bundle. Saved translations stay. |
| `DocumentURLHost.DocumentURL` | Public address of a page the caller may view, relative or absolute. |
| `DocumentSettingsPatch.NavHidden` | Hides a page in the navigation or shows it. |
| `DocumentSettingsPatch.EmailSubject` | Sets the subject of an email document, one line. |

Objects and classes hold the content of the operator. Do not delete them on
your own when the bundle is removed; offer it only when the operator asks for it.

`bundle.Schema` has the JSON form of the schema export in Studio. Check it in a
test with `bundletest.CheckSchema(t, schema)`: it reports invalid keys, class
names and field definitions without a database. The calls
check the rights of the given `Access`: classes need `classes.manage`. Pass the
access of the request, not `SystemAccess`, when a user starts the setup.

## Lifecycle hooks

After-events also end up in the event bus (`event_log`, docs/events.md). If you just want to react, subscribe better there: The delivery is permanent and repeated, Observe hooks are best-effort.

Events are `Kind × Action` (document/object/asset × create/save/publish/unpublish/delete/move/rename). `Before`-Hooks run synchronously in registry order; the first error terminates the mutation. A veto is reported as `&tonkago.HookVetoError{Message}` — the API then responds with 409 and the hook message. `Observe: true` makes a hook to the `After`-Hook: best-effort, errors are logged only. Version restore counts as `save`, Trash restore as `create`, System actions carry `UserID 0`.

## Declarative Studio integration (`tonkago.Integration`)

Instead of writing your own studio JS, declare a bundle in Go, as it should appear in the studio. The host generates from this the native Studio module (`StudioModuleJS`from the host under `/admin/plugins/<key>/integration-module.js` shipped behind the same plugin guard pipeline and loads it like any bundle module. `StudioModule` continues to win; both may be combined.

```go
func (b *bundle) Integration() tonkago.Integration {
	return tonkago.Integration{
		Tabs: []tonkago.TabSpec{{
			Kind: "ai-translate", Title: "Translation", Route: "/translate",
		}},
		ContextMenus: []tonkago.ElementActionSpec{{
			Key: "translate-page", Label: "Translate page",
			Icon: "translate", OnlyKinds: []string{tonkago.IntegrationKindDocument},
			ActionEndpoint: "/actions/translate-page",
		}},
		EditorActions: []tonkago.ElementActionSpec{{
			Key: "ai-check", Label: "AI check",
			ActionEndpoint: "/actions/check",
		}},
		WysiwygActions: []tonkago.WysiwygActionSpec{{
			Key: "rewrite", Label: "Rewrite", Icon: "auto_awesome",
			ActionEndpoint: "/actions/rewrite",
		}},
		FieldWidgets: []tonkago.FieldWidgetSpec{{
			FieldType: "demo_color", Widget: "select",
		}},
	}
}
```

Contract of all actions: The generated module POSTet JSON to `ActionEndpoint` (relative to the plugin prefix, i.e. `/admin/plugins/<key><endpoint>`) — with session cookie and `X-CSRF-Token` like the Studio API. Context menu/editor get `{kind, id, key, path, type}`, the WYSIWYG bar `{text, selection, field}`. JSON: `{message}` shows a toast (pure text, abbreviated), `{text}` is the WYSIWYG substitute. The plugin guard checks session, password stamp, CSRF and manifest permissions before each call.

`Integration.Validate()` checks identifiers, label length and endpoint paths at startup. Endpoints must stay within the plugin prefix. The host escapes embedded JSON, restricts field widgets to supported types and filters returned WYSIWYG HTML with `tonkago.SanitizeIntegrationHTML`.

## Custom object field types

```go
func FieldTypes() []tonkago.FieldTypeSpec {
	return []tonkago.FieldTypeSpec{{
		Name:            "demo_color",
		Label:           "Color (demo)",
		Group:           "Demo",
		EditorKind:      tonkago.EditorKindSelect,
		RequiresOptions: true,
		Validate: func(field tonkago.FieldSpec, value any) (any, string) {
			// (Value, "") or (nil, "type"|"option")
		},
	}}
}
```

The descriptor appears via `/admin/api/v1/fieldtypes` (`{name, label, group, editor_kind, requires_options}`); the studio chooses the generic widget after `editor_kind` (unknown types receive the text widget and the group "Other").

## Bundled bricks and project overrides

`Bricks()` of `bundle.BrickProvider` returns a file system with one folder per
brick: `<Root>/<key>/brick.json`, `render.html` and the declared CSS and scripts.
The root `"."` means that the brick folders are at the top.

The bricks load in this order, also after a reload in Studio:

1. Bricks of the bundles, in the order of registration.
2. Bricks of the project from `TONKAGO_BRICKS_DIR`. A folder with the same key
   overrides the brick of the bundle file by file: what the folder leaves out still
   comes from the bundle. See [adapting a brick](bricks.md#bricks-of-a-bundle).

The log names each override (`brick type overridden by a later source`). Studio
shows the result. List the included keys in `BrickKeys` of the manifest.

## Template functions

A bundle offers functions for the templates of the project with
`bundle.TemplateFuncProvider`:

```go
func (shopBundle) TemplateFuncs() template.FuncMap {
	return template.FuncMap{"shopPrice": Price}
}

// Price formats an amount in cents.
func Price(cents int64) string { … }
```

- Each name starts with the key of the bundle, followed by a capital letter. The key
  `my-shop` gives `myShopPrice`. Any other name stops the start with an error, so
  two bundles never collide.
- Export the Go function. A project that replaces `shopPrice` can then build on it.
- Return text or data. The page escapes it. A function that returns `template.HTML`
  or another type without escaping stops the start: put markup in a template or a brick.
- A function runs for every visitor and knows neither the page nor its rights. Load
  data in a page or brick controller.

## Brick styles and scripts

The brick manifest (`brick.json`) accepts `css` and `scripts` (simple file names next to `render.html`, sample `^[a-z0-9][a-z0-9_.-]*\.(css|js)$`). The site only delivers declared files of registered Brick types under `GET /brick-assets/<key>/<file>` (whitelist, `nosniff`, short cache time). `.Doc.LayoutStyles` / `.Doc.LayoutScripts` automatically embed the files of the bricks used on the site; the Brick styles are before the site build. `.Doc.BrickCSS` and `.Doc.BrickScripts` still provide the URLs for layouts without these helpers.

**Brick-CSS and Theme (Multisite).** Brick-CSS is shipped in the Cascade layer `tonkago-bricks` (`@layer tonkago-bricks { … }`). Every rule of the site frontend without layer therefore wins, regardless of specificity and order, without `!important`. Because the Brick styles are integrated before the site build, the layer is also the weakest compared to own layers of the theme (e.g. Tailwind). Brick-CSS contains only structure and mechanics (columns, scroll snap); colors, distances and radii are CSS variables with fallback, which sets one theme per site, e.g. in `frontend/<site-key>/`:

```css
:root { --tonkago-button-primary-bg: #0a5; --tonkago-button-radius: 0; }
```

A site that styles Bricks entirely in its own frontend omits the Brick CSS in the layout, for all or for individual bricks:

```html
{{ .Doc.LayoutStyles "main" "no-brick-css" }}
{{ .Doc.LayoutStyles "main" "no-brick-css:slider,grid" }}
```

Files with their own `@import`, `@charset` or `@layer` are shipped unchanged (cannot be nested). Manifest fields `icon`, `category` and `translations` as well as brick actions in Go (`tonkago.WithBrickAction`) are described in `docs/controllers.md`.

## Custom editables

In addition to the fixed methods (`.Input`, `.Textarea`, `.Wysiwyg`, `.Image`, `.Link`, ...), `.Doc.Editable.Custom "<type>" "<name>"` places any registry type — including folder extensions from `TONKAGO_EDITABLES_DIR` (example in skeleton: `scripts/ext-demo-setup.sh` creates `demo_quote`). The editable manifest can set `editor_kind` (`textarea`, `select`, ...); the renderer carries it as `data-tonkago-editor-kind` in the Editmode marker, and the Studio Iframe editor derives the generic widget from it (unknown types without indication get a text field).

## Styling bundle pages

Plugin Sites (`/admin/plugins/<key>/...`) run in own iframes and therefore do not inherit CSS of the studio shell. **`/admin/plugin-ui.css`** (Go-Constant `bundle.StudioStylesheet`It is generated from the same SCSS tokens and component parts as the studio itself.`studio/src/styles/plugin-ui.scss`, `studio/scripts/build-plugin-ui.mjs`If the studio design changes, the bundle pages move with you after the next deploy without any change of their own.

Incorporating:

```html
<link rel="stylesheet" href="/admin/plugin-ui.css">
<body class="plugin-page">
```

`plugin-ui.css` comes with `Cache-Control: no-cache` (revalidation via `Last-Modified`), the icon font under `/admin/plugin-ui/` with a tag cache. If the file is missing because the studio is not built (e.g. in Vite Dev mode), the core responds with 404 and then run `bun run build` in the studio. A dark mode does not exist in the studio, therefore not in the stylesheet.

Your own bundle CSS remains allowed, but should only contain bundle-specific rules (e.g. status colors, canvas) and use the studio tokens (`var(--tonkago-color-primary)`, `var(--tonkago-space-3)`, `var(--tonkago-radius-md)` ...), instead of copying colors and spacings.

**Class conventions**

| Area | Markup |
|---|---|
| Side frames | `body.plugin-page` > `header.page-bar` + `#notice.plugin-notice` + `main.plugin-body` > `.studio-page` |
| Bar | `header.page-bar` > `h1.sr-only` (name of the bundle, also names the Studio tab) + area tabs, right `.page-bar-actions`. No icon, title or version: Studio lists the versions under System settings, System health |
| Area tabs | `nav.document-subnav` > `a.document-subnav-item` with `aria-label` (+ `.document-subnav-item-active` and `aria-current="page"`) > icon + `span.document-subnav-label`. Studio shows the names on hover and gives every tab its own URL, for example `/admin/plugin-view/example/settings` |
| Cards | `.studio-cards` (raster) > `section.studio-card` (`.is-wide` = full width) > `header` (icon + `h2`) + content; `.studio-card-actions`, `.studio-card-fields` |
| Buttons | `button` (standard), `.primary`, `.danger`, `.danger-solid`, `.ghost`, `.icon-button`, `.is-small`; left as `a.button` |
| Form of the form | `.studio-field` > `label` + Entry + `small` (Note); rows with `.plugin-inline`, checkbox `label.checkbox`, groups `.plugin-checks`, switches `.studio-switch` |
| Lists | Toolbar `.plugin-toolbar`; tables without class get the data grid look, `.data-grid-wrap` > `table.data-grid` for scrollable grid |
| Status | `.studio-pill` with `.is-success`, `.is-danger`, `.is-warning`, `.is-primary`; text `.hint`, `.muted`; empty state `.studio-empty` |
| Notifications | `.plugin-notice` with `.is-info`, `.is-success`, `.is-error`, `.is-warning`; blank = invisible |
| Dialogues | native: `dialog.studio-dialog` > `form` + `.plugin-actions`; or as in the studio: `.studio-modal-backdrop` > `.studio-modal` (`-header`, `-body`, `-footer`) |
| Action bar | `.studio-action-footer` > `.studio-action-info` + `.studio-toolbar-actions` (sticky at the side end) |
| Icons | `<span class="material-symbol" aria-hidden="true">settings</span>` (Material Symbols, Ligature Names) |
| Other | `.plugin-progress > span[style=width:…]`, `.plugin-stack`, `.plugin-actions`, `.hidden` |

Example:

```html
<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8">
  <title>Example</title>
  <link rel="stylesheet" href="/admin/plugin-ui.css">
  <link rel="stylesheet" href="/admin/plugins/example/static/example.css">
</head>
<body class="plugin-page">
  <header class="page-bar">
    <h1 class="sr-only">Example</h1>
    <nav class="document-subnav" aria-label="Example">
      <a class="document-subnav-item document-subnav-item-active" href="/admin/plugins/example" aria-label="Overview" aria-current="page">
        <span class="material-symbol" aria-hidden="true">dashboard</span>
        <span class="document-subnav-label">Overview</span>
      </a>
      <a class="document-subnav-item" href="/admin/plugins/example/settings" aria-label="Settings">
        <span class="material-symbol" aria-hidden="true">settings</span>
        <span class="document-subnav-label">Settings</span>
      </a>
    </nav>
    <div class="page-bar-actions"><button class="primary is-small" id="create">New</button></div>
  </header>
  <div id="notice" class="plugin-notice" role="status"></div>
  <main class="plugin-body">
    <div class="studio-page">
      <section class="studio-card">
        <header><span class="material-symbol" aria-hidden="true">list</span><h2>Entries</h2></header>
        <div class="plugin-toolbar">
          <input type="search" id="q" placeholder="Suchen">
          <button id="reload" class="is-small">Reload</button>
        </div>
        <table>
          <thead><tr><th>Name</th><th>Status</th><th></th></tr></thead>
          <tbody>
            <tr><td>First</td><td><span class="studio-pill is-success">active</span></td>
                <td><button class="is-small">Edit</button> <button class="is-small danger">Delete</button></td></tr>
          </tbody>
        </table>
      </section>
    </div>
  </main>
  <dialog class="studio-dialog" id="edit-dialog">
    <form method="dialog">
      <h2>Entry</h2>
      <div class="studio-field"><label for="name">Name</label><input id="name" required><small>Required</small></div>
      <label class="checkbox"><input type="checkbox" id="active"> aktiv</label>
      <div class="plugin-actions"><button value="cancel">Cancel</button><button class="primary" value="save">Save</button></div>
    </form>
  </dialog>
</body>
</html>
```

Messages from JavaScript: `notice.className = "plugin-notice is-" + kind`, `notice.textContent = text` and `notice.hidden = false`. When the page loads `controls-v1.js`, the Studio shows them as its popup at the bottom right: it disappears by itself and can be closed. Without the Studio around the page the bar stays visible. Text that has to stay, such as a hint about a setting, belongs in an own `.plugin-notice` with another id. Do not write HTML into the bar, only its text is used. The popup is also available directly as the bridge action `toast` (see below).

## Studio services through the iframe bridge

Bundle admin pages run in same-origin iframes (`/admin/plugins/<key>/...`). The studio shell answers postMessage requests with the protocol envelope `{ "tonkago-bridge": true, version: 1, action, nonce, payload }` — only from the same origin, only with envelope. actions:

| Action | Payload | Answer |
|---|---|---|
| `ping` | – | `{ version: 1 }` |
| `session` | – | `{user_id, username, display_name, is_admin, perspective, permissions: []}` — the CSRF token will never be handed over via the bridge |
| `toast` | `{message, kind?: "info"\|"success"\|"warning"\|"error"}` | shows a toast in the studio shell |
| `confirm` | `{message, title?, confirm_label?, danger?}` | requests in the Studio dialogue and delivers `true`/`false`; `window.confirm` is locked in the plugin iframe (without calling time limit) |
| `refresh` | – | updates the trees (same signal as the SSE hub) |
| `open` | `{kind: "document"\|"asset"\|"object", id}` | opens the element as a workspace tab |
| `select` | `{kinds?: [...], types?: {document?: [...], asset?: [...], object?: [...]}}` | opens the element selector and delivers `{kind, id, path}` or `null`. `types` limits the choice per kind, for example `{document: ["email"]}`. An older Studio ignores it, so check the type on the server as well. |

Help function for plugin pages (copy yourself to the bundle page):

```js
function bridge(action, payload, timeoutMs = 15000) {
  return new Promise((resolve, reject) => {
    const nonce = `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    const onReply = (event) => {
      if (event.origin !== window.location.origin) return;
      const data = event.data;
      if (data?.["tonkago-bridge"] !== true || data.reply !== nonce) return;
      window.removeEventListener("message", onReply);
      data.ok ? resolve(data.payload) : reject(new Error(data.message));
    };
    window.addEventListener("message", onReply);
    window.parent.postMessage(
      { "tonkago-bridge": true, version: 1, action, nonce, payload },
      window.location.origin,
    );
    setTimeout(() => { window.removeEventListener("message", onReply); reject(new Error("bridge timeout")); }, timeoutMs);
  });
}
// bridge("toast", { message: "Gespeichert", kind: "success" });
// bridge("select", { kinds: ["object"] }).then((picked) => { ... });
```

Permissions are checked on the server side via `bundle.Host.Can`, not in the iframe; `session` is only for display.

## Native Studio modules (Studio SDK)

A trusted bundle can serve an ES module from its own admin handler alongside an iframe page. Set `BundleManifest.StudioModule = "/studio-module.js"`. Studio reads the permission-filtered registry at `/admin/api/v1/plugins` and imports registered modules from their bundle paths. It calls `init(sdk)` for each module. A failed import is logged and the loader continues.

The SDK supplies the host React instance via `sdk.h`, `sdk.Fragment`, `sdk.useState` and `sdk.render`. Use the [shared UI v1 catalog and example](https://github.com/TonkaGo/TonkaGoStudio/blob/main/docs/sdk-ui.md) for forms, grids, menus, dialogs and drag-and-drop references. Check `sdk.ui?.version === 1` before registering a replacement for existing iframe navigation. The base SDK stays at version 1.

Native modules execute with the Studio origin's privileges. Install only trusted modules. Server handlers must enforce the current user's permissions, workspace and site boundaries on each request.

| SDK call | Effects |
|---|---|
| `registerTab({kind, title, render})` | Own workspace tab (URL `/admin/module/<kind>`) |
| `registerNav({key, label, icon?, module, parent?, group?, replacesPlugin?})` | Entry in the administration/extension menu; `group` assigns it to a studio group (`media`, `communication`, `seo`, ..., as in the manifest), otherwise it is under “Extensions”; `replacesPlugin` hides the iframe menu entries of the specified bundle key as long as the native entry is registered |
| `registerContextMenu({kind: document\|asset\|object, label, action(node)})` | Entry in the tree context menu |
| `registerFieldWidget(fieldType, (field, value, onChange) => vdom)` | native widget for an object field type (beats the generic `editor_kind` widgets) |

Services include `session()` for display information, `openTab({module, title})`, `toast(message, kind)` and `refreshTrees()`.

### Custom subtabs in Studio

Use `sdk.SectionSubnav` for the same tab bar as the Studio editors. The module owns the selection state. Call `sdk.useState` inside a React component.

```js
export function init(sdk) {
  function ShopPage() {
    const [active, setActive] = sdk.useState("products");
    const items = [
      { key: "products", label: sdk.t("bundle.shop.Products") },
      { key: "orders", label: sdk.t("bundle.shop.Orders") },
    ];
    return sdk.h(sdk.Fragment, null,
      sdk.h(sdk.SectionSubnav, {
        items, activeKey: active, onSelect: setActive,
        ariaLabel: "Shop", controlsId: "shop-panel", showLabels: "all",
      }),
      sdk.h("div", { id: "shop-panel", role: "tabpanel" },
        items.find(item => item.key === active)?.label),
    );
  }
  sdk.registerTab({ kind: "shop", title: "Shop", render: () => sdk.h(ShopPage) });
  sdk.registerNav({ key: "shop", label: "Shop", module: "shop" });
}
```

`items` contains `{key, label, icon?}`; `onSelect` receives the key. `showLabels: "all"` is recommended for tabs without icons. For multiple instances, `controlsId` values must be unique. The plugin decides on the content, storage and navigation of its subpages; existing plugin menu points are not automatically merged. Iframe plugins still manage their tabs themselves and cannot use the React component directly. Native modules run as trusted code in the studio; server-side rights checks remain necessary.

## Scheduled jobs

The core runs a central scheduler (`jobs.Scheduler`) that performs recurring tasks in its own goroutines. Bundles declare their jobs via the optional interface `bundle.CronJobProvider` (analogous to `WorkerProvider`); the core registers them automatically on startup (name is prefixed with the bundle key, e.g. `shop:cleanup`), executes them in the background and monitors them.

```go
type CronJob struct {
    Name    string           // Bundle prefix is added by the core
    Every   time.Duration    // xor DailyAtt
    DailyAt string           // local time "HH:MM"
    Run     func(ctx context.Context) error
}

func (b *Bundle) CronJobs() []bundle.CronJob {
    return []bundle.CronJob{{
        Name: "cleanup", Every: time.Hour,
        Run: func(ctx context.Context) error { /* ... */ },
    }}
}
```

Semantics:

- **Interval** (`Every`): first run at start, then in interval. **Daily** (`DailyAt`): next time HH:MM local server time.
- **No overlap**: If a job is still running, the tick is skipped (counter) `skipped`); **Panics** are intercepted and noted as an error in the status.
- **Status in memory**: last run (start, duration, error), run counter and next appointment; after a restart, the scheduler counts again (persistent queue states such as newsletter dispatch are in the database).

Monitoring:

- **Admin API**: `GET /admin/api/v1/jobs/schedules` (Admins see all jobs; others only jobs from bundles whose manifest rights they own) and `POST /admin/api/v1/jobs/schedules/{name}/run` (CSRF-due, immediate run.
- **Bundle-side**: `Host.Scheduler()` (registration); and `Status()`/`RunNow(name)`) and `Host.Jobs()` (current background jobs of the job manager, e.g. progress of individual mailing runs). `newsletter:dispatch` (every 10 s); the progress is in its own tables.

Testing against a real database: `bundle/bundletest` creates a disposable database with core and bundle migrations per test (`bundletest.DB(t, "shop", migrations.FS)`, required is `TEST_DATABASE_URL`) and provides access for users and system.

Project-owned jobs register the project binary directly on their own scheduler (`tonkago.NewScheduler()` + `tonkago.WithScheduler(...)`); the same instance pointer can be closed in template helpers (`tonkago.WithTemplateFuncs`) and the status can be output on pages:

```go
scheduler := tonkago.NewScheduler()
_ = scheduler.Register(tonkago.SchedulerJob{
    Name: "project:heartbeat", Every: time.Hour,
    Run: func(ctx context.Context) error { /* ... */ },
})
tonkago.Run(args, stdout,
    tonkago.WithScheduler(scheduler),
    tonkago.WithTemplateFuncs(template.FuncMap{
        "cronJobs": func() any { return scheduler.Status() },
    }), /* ... */)
```

In the template: `{{ range cronJobs }}…{{ .Name }} {{ .Running }} {{ .Last.Error }}…{{ end }}`.

## End-to-end verification

The skeleton contains the demo bundle (`demobundle/`, public API only) with all points: admin area with Nav group and rights, own field type, custom editable, brick with CSS, publish veto, worker and public route. `bash scripts/ext-demo-e2e.sh` builds, starts against a throwaway postgres and checks everything end-to-end.

## Existing bundles

| Module | Key | Purpose |
|---|---|---|
| [TonkaGoSEO](https://github.com/TonkaGo/TonkaGoSEO) | `seo` | Metadata audits and analytics |
| [TonkaGoNewsletter](https://github.com/TonkaGo/TonkaGoNewsletter) | `newsletter` | Consent, subscriber lists and queued campaigns |
| [TonkaGoAI](https://github.com/TonkaGo/TonkaGoAI) | `ai` | Content assistance, translation, media and automations |
| [TonkaGoShop](https://github.com/TonkaGo/TonkaGoShop) | `shop` | Catalog, checkout and orders stored as objects |
| [TonkaGoPIM](https://github.com/TonkaGo/TonkaGoPIM) | `pim` | Import from CSV, Excel and JSON, variants and output channels |
| [TonkaGoForms](https://github.com/TonkaGo/TonkaGoForms) | `forms` | Form definitions built in Studio for native forms |

For a project using multiple modules, register each bundle once. Install the required project templates and assign permissions separately. A successful build verifies that the modules compile together. Verify their behavior against a published document and a restricted Studio account as well.

## SEO tags and dashboard cards

**`{{ .Doc.SeoHead }}`** in the (`<head>`) layout displays the document's search and sharing tags: `description`, `canonical` (explicit or the page URL), `robots`, Open Graph (`og:title/description/url/image/site_name/locale`) and Twitter Card. Values come from the document's SEO fields (`seo_title`, `seo_description`, `seo_canonical`, `seo_robots`, `og_image`); the OG image is publicly available as soon as the document is published, after which the helper attaches the bundles to (`tonkago.HeadProvider`).

```go
func (b *Bundle) HeadHTML(ctx context.Context, page tonkago.HeadPage) template.HTML {
	return template.HTML(`<script async src="https://example.test/a.js" data-site="..."></script>`)
}
```

`/robots.txt` comes from the core: By default, “everything is allowed except `/admin`” plus the `Sitemap:` line; the website setting `robots_txt` (per site or global) replaces the text.

**Dashboard cards** (`tonkago.DashboardProvider`): `DashboardWidgets(ctx, userID)` delivers `DashboardWidget{Key, Title, Icon, Link, Stats, Items}`. The core shows it on the studio dashboard; `Link` is an admin route of the bundle. Access rights check the bundle over `host.UserAccess(ctx, userID)` and `host.Can`.

## Bundle translations

Core converts `tonkago.LabelProvider` labels to `studio` entries named `bundle.<key>.<English label>`. Keep English source labels stable because changing them creates new keys. Go templates can bind `bundle.Translator(r)` to `t` for the request. Native Studio modules use the existing Studio function via `sdk.t("bundle.shop.Orders")`. The filter derives bundle names from stored keys. No separate database table or startup import is required.

Keep dynamic messages in the bundle catalog. A native Studio module can use
`sdk.t("bundle.shop.order_ready", { name, number })` for a catalog text such
as `Hello {name}, order {number} is ready.` In Go, import
`github.com/TonkaGo/TonkaGoCore/i18n` and use
`i18n.Format(bundle.Translator(r)("order_ready"), map[string]any{"name": name, "number": number})`
with the same label key. The formatter only substitutes values. Lookup,
language fallback and overrides stay with the existing translator.
Frontend templates and brick actions use [named placeholders](translations.md#named-placeholders).

Run `tonkago translations install` after installing or updating bundles. This adds missing entries and keeps saved edits. In Studio, open **Translations**, select `studio`, then choose **Bundle · <name>**. Edit a cell, save and reload the affected view. The explicit `--overwrite` option resets existing catalog entries across bundles and Core.

### Shipping translations in an external bundle

Keep language files in the bundle repository. For example, the SEO bundle embeds `translations/studio.json` with Go's `//go:embed` directive. Its `Labels()` method returns the decoded labels grouped by language. The file layout is private to each bundle. The Core uses the manifest key and the public provider interface, so third-party packages require no Studio registration for individual labels.

Studio uses the signed-in user's profile language across sites. Changes to Studio labels apply across the installation and require `settings.manage`. Use site-specific content for public copy. Check permissions on every server request, including calls from hidden menu entries. Pass the caller's access to document operations and scope site-specific queries to the intended site root. A user with access to multiple sites can otherwise see results from all allowed roots.

### Site-aware document lists

Pass `bundle.DocumentFilter{IncludeSite: true}` to receive `Document.SiteKey` on visible results. Use `SiteKey: key` in the filter to select one site before pagination and counting. An empty filter keeps the original cross-site view. The most specific matching site root wins, with the stored site ID as a fallback. A site key never grants access. Always pass the authenticated caller and check write permissions on each target.

## Website limits for roles

In Studio, open **Roles**, choose a role and select its websites under **Limit this role to websites**. Sites need a configured root document. Save the role and assign it under **Users**. For an individual exception, assign a separate role to just that user.

Leaving the list empty preserves access to all sites within the existing workspace grants. Selecting a site grants no extra rights. The deepest matching root determines the site. For example, grant editing on A and reading on B with two roles, each with its own document workspace. Roles add their grants together. Check every membership for broader rights. Administrators retain full access.

The selection covers document paths and features that check website permissions. Manage shared objects and assets with explicit workspace paths. Keep user administration and system settings in unrestricted roles. Restricting a role does not create a separate tenant or database.

### Site checks in third-party bundles

On an authenticated Studio plugin route, `host.AccessFromRequest(r)` and
`bundle.RequestAccess(r)` carry the current user's manifest restrictions.
For a document to qualify, its site must grant every key in `Permissions`
and at least one key in `AnyPermissions` when that list is populated.
An empty list adds no restriction. Ordinary workspace rights still apply.

For example, a role granting document access on two sites and a separate
role granting `example.edit` only on site A allow editing through a bundle
requiring `example.edit` on site A alone. A bundle offering several tools
must also check the specific tool permission. Pass the narrowed identity
to all related host methods.

For background work, resolve `host.UserAccess(ctx, ownerID)` from the
stored owner on each run. Check the current action permission and apply
`ForSitePermission` explicitly. Stop on a missing grant or inactive owner.
Reserve `SystemAccess` for trusted system tasks.

Read the identity from `host.AccessFromRequest(r)`. Check the feature permission first. For document operations, pass `access.ForSitePermission("example.edit")` to the host. It narrows existing workspaces. Multiple permission arguments are alternatives. For records stored by the bundle, check `access.HasSite("example.edit", record.SiteID)` or `HasSiteKey` against the server-owned record on reads and writes. ID zero and the empty key mean project-wide access. Always check the proposed destination too. Client filters cannot establish ownership.

`bundle.DocumentThemeHost.ThemeAccess` binds an authorized template action to a document. Use the returned access for all project file operations and validate the returned key again before applying stored proposals. Site-specific edits go under `templates/sites/<key>/site/`. Shared bricks require unrestricted access.

Site selections are stored as reserved `scope.site.<id>` entries in the existing role permission list. Preserve these entries when replacing role permissions over the API. Scope markers and feature permissions are replaced in one SQL statement. Removed roots stop matching scoped grants.

## Reading a complete document list

Use `host.ListDocuments` for one result page with an exact visible total. For reports that need every matching document, use `bundle.EachDocument`. The Core reads up to 500 candidates per batch, continues after the last path and checks view rights before invoking the callback. Site roots are loaded once per traversal when requested. The existing `bundle.Host` interface remains unchanged. The helper uses the optional `bundle.DocumentIterator` when available and falls back to pages on other hosts.

```go
access, err := host.AccessFromRequest(r)
if err != nil {
    return err
}
published := true
filter := bundle.DocumentFilter{
    Type: bundle.DocumentTypeDocument, Published: &published, IncludeSite: true,
}
return bundle.EachDocument(r.Context(), host, access.ForSitePermission("example.read"), filter,
    func(doc bundle.Document) bool {
        counts[doc.SiteKey]++
        return true
    })
```

Check the feature right before entering this handler and initialize `counts` as a map of site keys to counts. The iterator ignores `Page` and `PerPage`. Return false to stop early. Discard partial results on error. A traversal uses the supplied access and reads successive batches from live data. Concurrent moves can change which paths are visited. Avoid renaming or moving documents during a scan when consistent results matter.

### Local performance check

With `TEST_DATABASE_URL` pointing to a disposable PostgreSQL test server, run `TONKAGO_SCAN_BENCH=1 go test ./internal/bundlehost -run '^TestDocumentScanCost$' -count=1 -v`. The fixture uses one site, 10,000 published documents and administrator access. The test collects the document list in memory as the SEO report does.

| Local WSL measurement, median of three runs | Previous page loop | Single traversal |
| --- | ---: | ---: |
| SQL reads including site resolution | 460 | 22 |
| Elapsed time | 3.719 s | 69.8 ms |
| Cumulative Go allocations | 506.4 MiB | 21.3 MiB |

These numbers cover document retrieval only. Cumulative allocation counts include temporary objects and do not measure peak memory. Rendering, individual editable reads, report analysis and AI requests have separate costs.

## Reading working content in batches

For checks covering many documents, type-assert `host.(bundle.EditableBatchHost)` and call `DocumentEditablesBatch(ctx, access, ids)` with up to `bundle.EditableBatchSize` IDs (100). Keep the caller's feature-scoped access. Use `DocumentEditables` for individual documents or hosts without the optional interface. Existing implementations of `bundle.Host` require no changes.

The Core loads current paths, checks view rights per document and retrieves content only for permitted ID and path pairs. A move between the two queries invalidates the old pair. The result maps IDs to fields sorted by name. A saved draft replaces the entire live set, including when a field exists only in the live version. Private editor drafts are excluded as in the single read.

Missing, unreadable and empty documents have no entry. Treat absence as no content available for this read. Never use an empty batch result as an instruction to clear saved content. Check errors and cancellation before processing a batch. The limit bounds the number of documents, not their byte size.

For a local comparison, point `TEST_DATABASE_URL` at a disposable PostgreSQL test server and run `TONKAGO_EDITABLE_BENCH=1 go test ./internal/bundlehost -run '^TestEditableReadCost$' -count=1 -v`. Both modes read the same 10,000 documents. Each has two live fields and half have a single-field working draft. The expected result is 15,000 fields.

On the local WSL PostgreSQL 16 fixture, the median of three single-read runs was 7.830 s with 25,000 SQL reads and 79.0 MiB of cumulative Go allocations. Batches took 116.8 ms with 200 reads and 17.6 MiB allocated. This measures editable retrieval only. Peak memory and complete report latency depend on the content.

## Checking asset references

Use the optional `bundle.AssetCheckHost` extension with the authenticated caller. The Core reads IDs and paths and applies the same asset workspace view check as `GetAsset`. Pass up to `bundle.AssetCheckBatchSize` (100) IDs per call. A map entry set to `true` indicates a readable asset. An explicit `false` identifies a missing asset. An absent key means unknown or unreadable. Check map membership before reporting a missing record.

```go
if checker, ok := host.(bundle.AssetCheckHost); ok {
    for ids := range slices.Chunk(assetIDs, bundle.AssetCheckBatchSize) {
        status, err := checker.AssetAvailability(ctx, access, ids)
        if err != nil {
            return err
        }
        for _, id := range ids {
            if available, known := status[id]; known && !available {
                missing = append(missing, id)
            }
        }
    }
}
```

On other hosts use `GetAsset` and classify a reference as missing only when both the result and error are nil. Use `GetAsset` for metadata. Keep any cache local to one report and caller. Availability checks concern database records and do not inspect files on disk.

To reproduce the comparison, point `TEST_DATABASE_URL` at a disposable PostgreSQL server and run `TONKAGO_ASSET_BENCH=1 go test ./internal/bundlehost -run '^TestAssetAvailabilityCost$' -count=1 -v`. The fixture checks 10,000 distinct image records with administrator access. Median time across three runs in WSL with PostgreSQL 16 was 3.133 s for individual reads and 40.1 ms for batches. SQL reads fell from 10,000 to 100. Cumulative Go allocations fell from 30.4 to 2.7 MiB. This measures lookup cost, excluding report generation, disk access and AI calls.

### Tracking bundle changes

Pass the original request or scheduler context to every host operation.
For work triggered by an event, preserve its origin and depth. The Core
adds bundle attribution to existing element events. Avoid emitting a
second event for the same change. Use the [event log guide](events.md#following-a-change-in-studio)
to check the actor, website and operation. Keep credentials, request bodies
and private content out of custom events and system access reasons.

## Separate SQL accounts

Set `TONKAGO_AUTO_MIGRATE=false` and configure a separate
`TONKAGO_BUNDLE_AI_DATABASE_URL` for the AI host. Substitute the uppercase
manifest key with hyphens converted to underscores for another bundle.
A configured account is required to connect on startup. Without an override
the host uses the shared Core pool. Only direct `Host.DB()` calls change.
Use the CMS APIs for permission-checked content access.

Run `tonkago migrate up --core` with the maintenance connection, then
`tonkago migrate up --bundle ai` with the AI schema owner's connection.
Give the runtime role only schema usage, row access and sequence usage.
Keep migration credentials outside the server. Review every compiled bundle.
Go code in the same process can access its environment and other resources.
Separate database pools cannot isolate untrusted executable code.

## Named mail transports

Use the optional `bundle.MailProfileHost` to obtain `MailProfiles` for a
website and an authenticated identity. Resolve the actual selection with
`MailProfile`. Pass the authorized `Access`, `SiteID` and `Profile` when
sending a `bundle.RenderedMail`. For asynchronous jobs persist the user ID
and profile name and refresh the identity with `UserAccess` before dispatch.
Never persist the password or a previous authorization decision.

### Published content (RC branch)

Assert bundle.PublishedContentHost and call PublishedDocument(ctx, access, id, "")
or PublishedDocument(ctx, access, 0, path). Check the error and nil document
before reading live editables. View rights apply. The method rechecks publication
after reading. It does not provide a transactional snapshot. Apply your own
site and field selection before exposing data to external audiences.
