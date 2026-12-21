# Assets: files, images, videos

All uploaded files are kept in the **Assets** area. The original always stays as
it is, preview images are calculated from it.

## Upload

Drag files into the tree or the overview. Large files are sent in parts, up to
10 GB. You need the right **Assets hochladen** (upload assets, `assets.upload`)
and **Create** in the target folder.

Every upload is checked, no matter where it comes from:

| Check | Result |
|---|---|
| Programs (Windows, Linux, macOS), scripts | rejected |
| HTML, PHP and files with an embedded script | rejected |
| ZIP, JAR, APK | rejected |
| Word, Excel, PowerPoint (`.docx`, `.xlsx`, `.pptx`) | currently rejected as well; upload them as PDF |
| SVG | sanitized, limited to 64 MiB, one root element, 64 nesting levels and 100,000 elements |

Replacing a file requires upload permission and **Save** on the asset.
Direct and chunked uploads share the same content checks. Bundle image
imports through `ImportImage` use the Core permission and image processing
services. [Form attachments](forms.md) have separate rules before storage.

TonkaGo **does not include a virus scanner**. If you accept files from strangers,
put one in front of it.

## Who can open a file

At first, an uploaded file is only visible in the studio. It becomes public as
soon as a **published page** uses it: in an image, gallery or video field, in a
[brick](bricks.md) with the field `asset_id` or `asset_ids`, as a link in the
text, or as the preview image for social media.

### Files of data objects

Files of a product or a news entry do **not** become public automatically, even
if the object is published. Only what a page really outputs can be opened.
TonkaGo adds a signature to these addresses:

```html
{{ .Doc.Asset.Image .Data.image "card" }}            <!-- /thumb/card/26?s=… -->
<a href="{{ .Doc.Asset.URL .Data.manual }}">Manual</a>   <!-- /asset/31?s=… -->
```

In a [controller](controllers.md#files-of-objects), use `c.AssetURL(…)` and
`c.ThumbnailURL(…)`.

| Call | Result |
|---|---|
| Link from the page | the file is delivered |
| `/asset/27` guessed, without a signature | 404 |
| Signature of the preview image used for the original or another size | 404 |
| Link from the page, but no published object uses the file any more | 404 |

Example: a product has an image and an internal calculation. The template only
shows the image, so the calculation stays locked, even if the controller reads
it.

What you should know:

- Always let TonkaGo create the addresses. A hand-written `/asset/26` does not
  work for object files.
- A signed link can be passed on and does not expire. The controller may only
  output files for individual people after it has checked the login.
- A new `TONKAGO_SESSION_SECRET` makes old links invalid. Regenerate statically
  generated pages afterwards.
- If a published page also uses the file directly, the file is public without a
  signature, as described above.

## Edit images

**Edit** opens the image editor: crop, rotate, mirror, scale and set the focus
point. The result is a new version. The **focus point** always stays in the
image when it is cropped. The [AI bundle](https://github.com/TonkaGo/TonkaGoAI)
adds editing by text.

## Thumbnails

Under **Administration → Media** you create named sizes, for example `card` and
`content`. Templates only mention the name:

```html
{{ .Doc.Asset.Image 42 "card" }}
{{ .Doc.Asset.Image .Data.image "card" (dict "class" "rounded" "alt" "Title") }}
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "content") }}
```

The image helpers emit native lazy loading by default. For a prominent
image visible immediately on page load, request eager loading explicitly.

```html
{{ .Doc.Editable.Image "hero" (dict "thumbnail" "content" "imgAttributes" (dict "loading" "eager" "fetchpriority" "high")) }}
{{ .Doc.Asset.Image 42 "card" (dict "loading" "eager") }}
```

Responsive configurations emit `<picture>` sources for their media queries.
At standard density the frontend offers 1× and 2× URLs when the pixel
limit allows it. An explicit non-standard multiplier uses the configured
size directly so automatic density selection cannot replace it. A direct
request with `density=1` or `density=2` still selects that density.

Studio uses shared output options such as format, quality and resolution
for the configuration. Variants can define their own processing steps.
The rendering API also honors stored per-variant overrides. Studio
normalizes legacy output overrides to the shared settings when saving.
An empty transformation list in pipeline-only mode preserves the source
dimensions before applying the resolution factor.

| Setting | Values |
|---|---|
| Mode | `focus` crop around the focus point, `fit` scale to fit, `stretch` stretch |
| Format | `auto` (WebP, otherwise JPEG), `jpeg`, `png`, `webp`, `avif`, `gif`, `tiff`, `original` |
| Quality | compression |
| High resolution | factor for high-density displays |
| Variants | own size per media query, for example `(max-width: 600px)` |
| Steps | `cover`, `contain`, `resize`, `crop`, `scale_width`, `scale_height`, `trim`, `grayscale`, `sepia`, `sharpen` |

Only the address instead of the whole image, for example for a background:

```html
{{ $t := .Doc.Asset.Thumbnail 42 "card" }}
<div style="background-image: url('{{ $t.URL }}')"></div>
```

### Updating and checking thumbnails

After a configuration change, Studio schedules background generation
of the base image and responsive variants. The next public request can
also generate a missing rendition immediately. The storage key covers
the source checksum, focus and crop metadata, region, size, format,
quality, transformations and output flags. A changed or removed preset
clears its own directory. Replacing the source or changing the focus or
crop clears all its derived sizes. The older single-hash marker triggers
one full refresh per asset when the background job next runs.

The Studio and public image thumbnail endpoints send an `ETag` and
`Cache-Control: private, no-cache, must-revalidate`. An unchanged request
with `If-None-Match` can receive `304` with no body after access checks.
A changed rendition returns new bytes and a new tag. A public file that
loses its last valid public reference cannot be retrieved using the old tag.
Old browser entries from before this update can remain fresh for their
previous one-hour lifetime. Reload without cache to check immediately.

Thumbnail configuration changes also invalidate shared and static page
HTML through the [page cache](performance.md#html-cache-dependencies).
The next eligible page request rebuilds the markup. Shared settings can
affect more than one site. Browser HTML caching can still last 60 seconds.
Use Studio's asset thumbnail clearing action to discard generated images
for one asset. Keep the original file in place.

## Videos

Separate configurations create videos in several sizes (MP4, WebM) and a still
image:

```html
{{ $v := .Doc.Asset.VideoThumbnail 43 "content" }}
```

This needs `ffmpeg` and `ffprobe`; the official image contains both. The work is
done in the background, and videos are never enlarged.

## Output a folder

```html
{{ range .Doc.Asset.Children 12 "image" }}
  {{ $.Doc.Asset.Image .ID "card" (dict "alt" .Alt) }}
{{ end }}
```

`12` is the ID of the folder. `Children` returns the direct entries,
`Descendants` also the subfolders, but only files that are already public.

## Metadata, replacing, usage

- **Metadata:** title, alt text, copyright and custom fields. The studio shows
  EXIF data.
- **Replace** (**Upload new version**): new file, same links. All pages show the
  new image afterwards.
- **Dependencies:** shows where a file is used before you delete it.
- **Download:** single files or several as ZIP.

## Clean up

```bash
tonkago assets cleanup-orphans           # lists files without an entry
tonkago assets cleanup-orphans --apply   # deletes them
```

## For bundles

`bundle.ImageAssetHost` edits images, `bundle.ImageImportHost` and
`bundle.VideoImportHost` import media with copyright, see
[bundles.md](bundles.md#importing-images-bundleimageimporthost).
