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
controls are the alt-text input below the image and a small context menu for
selecting or removing the asset. Dragging an image from the asset tree onto
the editable selects it. Asset selection reads metadata through the
authorized asset API; the image updates in place and retains the editable's
thumbnail preset. Area-brick image markers receive the same controls and
update the brick payload without requiring a save first. Crop, marker,
open-in-tree, and upload actions are not currently available from this
context menu. Search is available within the "Bild auswählen" asset selector.

## Implementation

- `internal/render/view.go` resolves asset metadata and shares one image HTML
  builder between `.Doc.Image` and image bricks.
- `internal/editables/embedded/editables/image/render.html` renders the
  ordinary image editable.
- `bricks/image/render.html` uses the same `<figure>` class and generated
  image HTML.
- `studio/src/studio/features/documents/IframeLayoutEditor.tsx` adds only
  edit-mode controls without substituting a separate image layout.
