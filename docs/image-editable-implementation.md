# Image Editable

Image editables and image bricks use the same server-side image renderer.
The preview preserves the image, responsive `<picture>` sources, caption,
and dimensions from the page instead of replacing them with a separate
editor preview/settings panel.

## Metadata and overrides

- Asset alt text and title are read from the selected asset's metadata.
- A non-empty alt text entered below the image editable takes precedence
  over the asset's localized alt text. Clearing the editable override
  returns to the asset value.
- Image title is managed on the asset. Legacy per-editable title and link
  values remain stored but are not rendered.
- Captions remain content on the editable/brick and are rendered as
  `<figcaption>`; they are not image metadata.

## Edit mode

The existing page-rendered image remains in place. The only image-specific
controls are the alt-text input below the image and the image-options menu.
Page images and image bricks use the same `data-tonkago-editable` marker and
Studio handler. The menu supports asset search, crop editing, clickable
hotspots and markers, opening the asset in a tab, locating it in the asset
tree, upload, and clearing the selection. Changes patch the editable payload
immediately; the page's ordinary save/publish flow persists them.
When no image is selected, edit mode renders a shared 240px-wide, 160px-high
minimum drop target; the public render remains empty.

Uploads use an explicit folder ID or path when configured. `.Doc.Editable.Image`
accepts `uploadFolderID` or `uploadPath`; the image brick explicitly passes
its `upload_folder_id` setting as `uploadFolderID` to `.Doc.Editable.Image`. Stored
data alone does not configure the upload destination. With neither option, the Studio creates or
uses the `uploads` folder at the asset root. The selected asset's thumbnail
preset is retained. Dragging an image from the asset tree onto the editable
also selects it.

Crop coordinates are stored as percentages and applied by the shared Core
image renderer. Hotspots and markers render as overlays on the public image;
only safe relative, HTTP(S), `mailto:`, and `tel:` destinations become links.
Overlays do not intercept editing in the Studio preview.

## Implementation

- `internal/render/view.go` resolves asset metadata and shares one image HTML
  builder and crop/hotspot renderer between `.Doc.Editable.Image` and image bricks.
- `internal/editables/embedded/editables/image/render.html` renders the
  ordinary image editable.
- The image brick's `render.html` calls the same `.Doc.Editable.Image` renderer with
  the thumbnail and upload-folder options from its settings.
- `studio/src/studio/features/documents/IframeLayoutEditor.tsx` routes both
  page and brick images through one image-editing handler.
