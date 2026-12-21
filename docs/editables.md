# Editables

Editables are named studio-editable content in page and email templates, and the core provides the following template methods, all grouped into namespaces on the document by purpose:

| Namespace | Content |
|---|---|
| `.Doc.Editable.*` | Place Editables: `Input`, `Textarea`, `Wysiwyg`, `Image`, `Link`, `Select`, `Custom`, `Value`, on pages additionally `Area` and `Brick` |
| `.Doc.Asset.*` | Assets: `Thumbnail`, `Children`, `Descendants`, `List`, `Images` |
| `.Doc.Object.*` | Objects: `List`, `ByID`, `ByPath` |
| `.Doc.Translation.*` | Translations: `Translate`, `T` (see `translations.md`) |
| `.Doc.Property` | Resolved element property (incl. inheritance): `{{ .Doc.Property "key" }}` |

## Properties in the template

`{{ .Doc.Property "key" }}` returns the resolved property of the document (own + inherited, next ancestor wins; missing → `nil`). Fields: `Key`, `Type`, `Data`, `Inheritable`. For reference types (`document`, `asset`, `object`), additionally `ID` and the resolved `Path` is set. If a reference points to a **folder** (page/asset/object folder — pullable into the property in the studio via drag&drop or picker), `IsFolder` is true and `Children` contains the direct children (`ID`, `Key`, `Path`, `Type`, `Published`) for looping through:

```html
{{ with .Doc.Property "gallery" }}
  {{ if .IsFolder }}
    {{ range .Children }}<img src="{{ .Path }}" alt="{{ .Key }}">{{ end }}
  {{ else if .Path }}
    <a href="{{ .Path }}">{{ .Path }}</a>
  {{ end }}
{{ end }}
```

For optimized images (thumbnail presets with `srcset`/`<picture>`) use the `.Doc.Asset.Thumbnail` function with the child ID — `URL` alone is sufficient for a simple `<img>`, `.HTML` renders the complete responsive markup:

```html
{{ with .Doc.Property "gallery" }}
  {{ if .IsFolder }}
    {{ range .Children }}
      {{ with $.Doc.Asset.Thumbnail .ID "teaser" }}
        {{ .HTML }}
      {{ end }}
    {{ end }}
  {{ end }}
{{ end }}
```

Alternatively, the URL directly (without `<picture>`):

```html
{{ range .Children }}<img src="{{ ($.Doc.Asset.Thumbnail .ID "teaser").URL }}" alt="">{{ end }}
```

The preset name (`"teaser"`) must correspond to a defined thumbnail configuration.

Also available in Brick templates (``{{ .Doc.Property "key" }}``, same resolver as on pages).

For editables, assets, objects and translations, there are no flat calls to the document; they are addressed solely through their namespace. Within `range` or `with`, `$.Doc` refers to the document; simpler is a variable such as `{{ $asset := .Doc.Asset }}` before the loop.

| Editable | Template call | Utilisation |
|---|---|---|
| Input input | `.Doc.Editable.Input` | Single-line text |
| Textarea | `.Doc.Editable.Textarea` | Multi-line text |
| WYSIWYG | `.Doc.Editable.Wysiwyg` | Formatted text |
| Image | `.Doc.Editable.Image` | Image from the assets |
| Link | `.Doc.Editable.Link` | Link with text and other properties |
| Selection | `.Doc.Editable.Select` | Selection for template or layout settings |
| Customs | `.Doc.Editable.Custom` | Registered additional editable type |

Checkbox, Multiselect, Table, Numeric, Date, PDF, Video, Snippet, Renderlet and Block are not their own template methods, but are registered as embedded core types in the binary.`internal/editables/embedded/editables/core_*` With slash keys `core/checkbox`, `core/multiselect`, `core/table`, `core/numeric`, `core/date`, `core/pdf`, `core/video`, `core/snippet`, `core/renderlet`, `core/relation`, `core/relations`, `core/block`) — they are available on every fresh installation and survive volume losses. `{{ .Doc.Editable.Custom "core/video" "name" }}`; the studio binds the respective widget to the marker (the studio recognizes the types) `data-tonkago-type="core/…"`The templates only render content (public e.g. text/numbers, multi-select values as text, PDF object); drop zones, menus and widgets are built by the studio editor itself (image/video/PDF/).
Snippet/renderlet as dashed zones with ⋯ menu at the top right, drag&drop from the trees, crop/marker as non-destructive percentage data. **No more markup** (no backend link list): Templates solve the goals themselves `.Doc.Editable.Relation "name"` (individual, direct access without loop) or `.Doc.Editable.Relations "name"` (Looping list), `TemplateReference` with `Type`/`ID`/`Key`/`Path`/`Label`/ `Published` and `Document`/`Asset`/`Object`-Payload on — Details in `docs/template-helpers.md`In the edit mode, the placeholder zone remains as before. For own markup on the link (button, picture in the link) `.Doc.Editable.LinkData "name"` (resolved URL/title/target/blank/rel/parameter/anchor) and `.Doc.Editable.LinkedImage "bild" "link"` for standard case — details in: `docs/template-helpers.md`.
The stored data forms of the built-in custom types (as it writes the studio):

| Type | Data form | Public rendered |
|---|---|---|
| `core/checkbox` | `{ "checked": bool }` | Checkbox input (deactivated) |
| `core/date` | `{ "value": "YYYY-MM-DD" }` | Date text |
| `core/numeric` | `{ "value": number }` | Number text |
| `core/multiselect` | `{ "values": [string] }` | Values as text |
| `core/video` | `{ "asset_id": string }` | `<video>` with Poster/Renditions |
| `core/pdf` | `{ "asset_id": string }` | PDF-`<object>` |
| `core/snippet` | `{ "document_id": string }` | Rendered snippet document |
| `core/renderlet` | `{ "document_id": string }` or `{ "object_id": string }` | Rendered document/object |
| `core/relation` | `{ "value": { "type", "id" } \| null }` | nothing (goals over `.Doc.Editable.Relation`) |
| `core/relations` | `{ "values": [{ "type", "id" }] }` | nothing (goals over `.Doc.Editable.Relations`) |
| `core/embed` | `{ "url": string }` | responsive 16:9 iframe (YouTube/Vimeo/Dailymotion) |
| `core/table`, `core/block` | See embedded templates | Table/Block HTML |

ScheduledBlock is still not a core method.

## Presentation in the studio (editor comparison)

In the edit mode, the fields of the quiet editor presentation follow:

- text, text area and WYSIWYG-fields are in the page typography without visible boxes; a subtle dashed border and the field name label appear only at Hover/Focus.
- Blank image, video and PDF fields are bright dotted drop zones (icon above a line of text: “Upload, add or drop image right here”, “Click to add a video”, “Download a document asset here”). A click opens the element selection, drag and drop from the asset tree fills the field; the ••• menu at the top right provides search, upload (picture only), crop/marker (picture only), open/in-tree (picture only), and blank. **None** Empty player – the player with a still image (`preload="metadata"`) Appears only with set video.
- Snippet and renderlet zones (“Snippet here”, “Shut element here”) open the selection by click; filled they show status line plus ••• menu (search/emptiness). Both zones also accept elements from the trees via drag-and-drop: Snippet only snippet documents (stored as `document_id`, such as the selection), renderlet documents and objects (folders are rejected) – each with the same validation as the selection.
- The image menu (•••) offers cropping and markers/hotspots as dialogs with image preview (drawing to crop or setting markers/drawing hotspot, name/title/link per overlay, removing, transfer saves `crop`/`hotspots`/`marker` in the editable), opening (asset tab) and “In the tree” – this changes the sidebar into the asset tree, folds the path and highlights the asset.
- Link fields receive internal elements from the trees via drag-and-drop (document/asset): The target is filled with the same internal URL and validated as when selected in the dialog (`/_tonkago/document/<id>` or `/asset/<id>`). External `https://` targets are still typed in the editing dialog; the existing input and selection function remains unchanged. The drop handlers of the remaining fields (images, bricks, areas, ReferenceInput) are not affected.
- The selection window is global for pages, assets and objects (a table with preview/icon, name, type and path, search, type-select and pagination across the grid endpoints). `/documents/grid`, `/assets/grid`, `/objects/grid`The type filters of the individual editables are set and cannot be softened in the selection window: Video editable only `video`, picture-editable only `image`PDF-Editable only `document`, snippet-editable only `snippet`, link destination for documents only `page`/`link`If a picker is limited to exactly one type, the type select shows only this option and is locked; the selection validation (type and rights) takes effect as before.
- The eye switch (“Show Editables”) surrounds all the editables with dashed lines and shows their names when active; without active switches, the fields remain calm and only respond to hover/focus.

## Placement

```html
{{ .Doc.Editable.Input "headline" (dict "placeholder" "Headline") }}
{{ .Doc.Editable.Textarea "intro" (dict "placeholder" "Einleitung") }}
{{ .Doc.Editable.Wysiwyg "body" }}
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero" "title" "Bild hierher ziehen") }}
{{ .Doc.Editable.Link "cta" (dict "class" "button") }}
{{ .Doc.Editable.Area "content" (dict "allowed" (slice "headline" "wysiwyg") "limit" 5) }}
{{ .Doc.Editable.Brick "image" (dict "asset_id" "7") }}
```

`dict` generates the options, `slice` lists. Area options (`allowed`, `limit`, `label`) describes `docs/controllers.md`. In edit mode, the core marks the editables for the studio preview; publicly, the stored content is output without these markers.

## Input and Textarea

Both are edited directly in the layout in the studio. `placeholder` shows a clue for an empty field. Input is single-line, text area multi-line.

## WYSIWYG

The editing is done directly in the layout. The formatting bar appears close to the active field and can be reached with Alt+F10; Escape leads back to text.

Optionally, `toolbar` controls the visible functions:

```html
{{ .Doc.Editable.Wysiwyg "body" (dict "toolbar" (slice "bold" "italic" "link" "internalLink")) }}
```

Without an option, the full bar appears; an empty list `(slice)` hides it. The default order is preserved. Invalid values or names show an error in the edit mode and prevent initialization of the affected editor.

are available; `undo`, `redo`, `format`, `bold`, `italic`, `underline`, `strike`, `alignLeft`, `alignCenter`, `alignRight`, `alignJustify`, `orderedList`, `bulletList`, `outdent`, `indent`, `link`, `internalLink`, `unlink`, `copy`, `cut`, `paste` and `clear`. `link` opens the URL input, `internalLink` the internal element selection.

The selection only limits controls, not keyboard, paste or allowed HTML. The server-side HTML Allowlist applies regardless. WYSIWYG fields in Bricks use the same toolbar configuration in the field manifest or expressly the `toolbar` option on the editable call; a template option takes precedence.

### Format templates

Additional templates may be in `templates/site/wysiwyg-styles.json`:

```json
{
  "styles": [
    { "label": "Einleitung", "tag": "p", "class": "tonkago-rte-lead" }
  ]
}
```

The class must start with `tonkago-rte-`; CSS rules belong in the site theme; allowed are `p`, `h1`–`h6`, `blockquote` and `pre`; the file is validated and loaded at server startup; the HTML sanitizer receives this class family and text orientation; other classes and inline CSS are removed.

## Image

`thumbnail` selects a thumbnail configuration, `title` is the note in the edit mode. `uploadFolderID` or `uploadPath` control the upload destination; otherwise, `uploads` is used in the asset root directory. Blank images show a drop surface in the edit mode, publicly no placeholder. The upload destination is expressly passed via the template option; data stored with the same name alone does not configure it.

Alt text and title come from the asset metadata; an explicitly set alt text on the editable has priority. The image menu offers selection, upload, cropping, markers/hotspots, opening and finding of the asset. `imgAttributes` the following shall be indicated:

```html
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero" "imgAttributes" (dict "class" "hero" "loading" "lazy")) }}
```

Also supported are `pictureAttributes`, `sourceAttributes`, `useDataSrc`, `disableImgTag`, `alt` and the Go callbacks `pictureCallback`, `sourceCallback`, `imgCallback`. Usual non-critical attributes as well as `data-*` and `aria-*` are allowed; URL and event handler attributes are rejected.

For asset IDs from object fields or controller data, the same output is also available without an editable:

```html
{{ $image := .Doc.Asset.Thumbnail .Data.image "content" }}
<img src="{{ $image.URL }}" alt="Beispiel">
{{ $image.HTML (dict "alt" "Beispiel" "imgAttributes" (dict "class" "teaser" "loading" "lazy")) }}
```

`.URL` provides the standard URL; `.Media "(max-width: 600px)"` Provides the URL of a configured Media Query. `.HTML` Supports the same image attributes and callbacks as the Image Editor. Public HTML contains 1x/2x`srcset`, if the 2x output is safely within the pixel boundary; otherwise, the URL will remain without a 2x alternative. For transformation chains, the pixel density is scaled according to the chain: A 2x image does not gain any additional image detail after a reduction.

For asset folders, `.Doc.Asset.Children folderID` delivers direct children and `.Doc.Asset.Descendants folderID` all descendants. Optionally, a second argument limits the type (`folder`, `image`, `document`, `video`, `audio`, `other`). The preview takes into account only readable entries and searchable subfolders. `.Doc.Asset.List` resolves stored asset ID lists. The returned entries have `ID`, `Type`, `IsImage`, `Alt` and `Title` and can be expressly handed over to `.Doc.Asset.Thumbnail`.

## Link

The edit mode shows the link and an edit dialog. The dialog supports text, destination path, window destination, parameters, anchor, title, access button, relation, tab index and class. Documents and assets can be selected internally - or dragged from the tree to the link field (see "Representation in the Studio"). The template option `class` complements the class. For `_blank` is set without explicit relation `rel="noopener"`.

## Selection

`store` contains pairs of value and label, `defaultValue` sets the pre-selection in edit mode. Publicly, `Select` itself renders nothing; `.Doc.Editable.Value` reads the stored value:

```html
{{ .Doc.Editable.Select "color" (dict "store" (slice (slice "light" "Hell") (slice "dark" "Dunkel")) "defaultValue" "light") }}
<p>Farbe: {{ .Doc.Editable.Value "color" }}</p>
```

## Own editable types

Additional types are under `TONKAGO_EDITABLES_DIR` and are placed with `{{ .Doc.Editable.Custom "typ" "name" }}`. The manifest can control the studio widget via `editor_kind`. The built-in types `input`, `textarea`, `wysiwyg`, `image` and `link` are protected. An unknown type does not render anything publicly. More information about the extension can be found in [bundles.md](bundles.md).

Example – make the studio widgets responsible for video / PDF / snippet (any folder name, the manifest key controls the marker type):

```text
<editables>/core_video/brick.json   →  "key": "core/video"
<editables>/core_video/render.html  →  {{ if .asset_id }}<video …>{{ end }}
```

```html
{{ .Doc.Editable.Custom "core/video" "trailer" }}
{{ .Doc.Editable.Custom "core/pdf" "broschuere" }}
{{ .Doc.Editable.Custom "core/snippet" "teaser_snippet" }}
{{ .Doc.Editable.Custom "core/renderlet" "produkt_teaser" }}
```

Multiselect and Checkbox need the widgets that the studio expects in Editmode: `<select multiple data-tonkago-values="[…]">` and the `<input type="checkbox">` as markers themselves.
