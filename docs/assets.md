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

### File checks and browser previews

For `.jpg`, `.jpeg`, `.png`, `.gif`, `.webp` and `.pdf`, the file signature
must match the supplied extension. Renaming a file does not convert it.
Names containing control characters or ending in a space or dot are rejected.

For detected JPEG, PNG, GIF and WebP files, Core reads the dimensions from
the first 1 MiB before saving. The limits are 150 million pixels and 65,535
pixels per side. If a valid photo has too much metadata before its dimensions,
export a copy with less metadata. These checks do not decode every frame or
validate every byte of a PDF. Public forms keep their stricter 50 million
pixel limit. Bundle image imports and edits check dimensions before decoding
the full image and retain their 8,192 pixel side limit.

Public originals, Studio originals and previous versions disable browser
type guessing. SVG responses use a sandbox that blocks scripts and external
resources. HTML, generic XML and JavaScript responses are served as downloads.
These response rules also apply to existing files without rewriting them.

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

### Originals of images

A page that shows an image releases its [thumbnails](#thumbnails), not the
original. Visitors can open the original only if

- a template or controller outputs its address with `.Doc.Asset.URL` or
  `c.AssetURL(…)`; TonkaGo then signs the address, or
- a published page links the file itself: in a link field, in a link in the text
  or with a link document.

A guessed `/asset/7` of a photo in a gallery answers with 404. An address of the
original written by hand in a template does not work either. SVG files, PDFs,
videos and other files have no thumbnails that replace them; they stay open at
their plain address as soon as a published page uses them.

### Files of properties and folders

A page can also show files that are not in one of its fields:

- the value of an [asset property](properties.md) that a published page has or
  inherits, for example a background image,
- the files of a folder that such a property names,
- the files of a folder that is selected in a gallery or slider brick.

They follow the rules for data objects below: the page that outputs the file
signs the address, a guessed address stays closed. Editors can only choose a
folder if they may view every file in it.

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

### Where previews are stored

Generated image files live in asset storage under
`thumbs/<asset ID>/<preset>/`. In the local Docker demo this is
`/data/storage/thumbs/` on the persistent data volume. Video previews use
`video-thumbs/`. The database holds settings and asset metadata. It does
not store the generated image bytes. Keeping the cache across restarts
avoids regenerating every size on the first visit. Custom download sizes
are generated on demand and are never saved to this cache.

### Watermarks

In the thumbnail editor, add **Watermark** after resizing. Pick a text
(up to 128 characters, white with optional shadow) or an image asset
(PNG, JPEG or WebP up to 8 MiB and 4096 pixels per side). Transparent
PNGs preserve the underlying photo. Choose a corner or the centre,
opacity (1–100%), inset and font size or maximum logo width in pixels.
The renderer applies the density multiplier and scales down the mark to fit.
There is one final watermark per pipeline. Independent responsive pipelines
need their own step. Remove the step to disable it.

The editor needs settings management and view access to the logo. Only
choose an asset suitable for public display. Replacing it invalidates the
cached rendition. A missing logo fails rendering. Other presets and original
files remain unchanged. Watermarking is not an access restriction.

### Updating and checking thumbnails

After a configuration change, Studio schedules background generation
of the base image and responsive variants. The next public request can
also generate a missing rendition immediately. The storage key covers
the source checksum, focus and crop metadata, region, size, format,
quality, transformations and output flags. A changed or removed preset
clears its own directory. Replacing the source or changing the focus or
crop clears all its derived sizes. The older single-hash marker triggers
one full refresh per asset when the background job next runs.

Full rebuilds select image and video IDs separately. Folders, PDFs and
other unrelated assets are skipped before loading individual records.
Each job checks the current asset type again. Public and Studio requests
still check visibility or permissions before serving cached bytes.

Within a preset, the base image and a responsive variant with identical
effective settings share a file. An empty transformation list and a missing
list are equivalent after resolving variant overrides. Changing only
**Downloadable** also reuses the file. The HTTP validator changes when the
response switches between an inline preview and a download.

On the first background refresh after upgrading to the v2 cache marker,
Core rebuilds older marked preset directories once to retire redundant
keys. Use the Studio thumbnail rebuild action to trigger a refresh.
This may temporarily increase CPU usage. No manual file deletion is needed.
Deleting an image or its parent folder clears its preview directory.
The original remains available for restoration through the recycle bin.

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
`Descendants` also the subfolders, but only files that are public
or that a published page may show through a property or a selected folder.
The folder ID in the template alone does not release anything.

## Metadata, replacing, usage

- **Metadata:** title, alt text, copyright, licence and custom fields. The studio shows
  EXIF data.
- **Replace** (**Upload new version**): new file, same links. All pages show the
  new image afterwards.
- **Dependencies:** shows where a file is used before you delete it.
- **Download:** single files or several as ZIP.

## Time-limited links

**More > Time-limited link** opens a file without an account until the link ends.
It works for unpublished files too and always delivers the current version. Duration,
password and rights are the same as for [pages](documents.md#time-limited-links).
Folders have no links.

## Licences

**Licence** holds the name or number of a licence, **Licence valid until** its last
valid day. The metadata keys are `license` and `license_until` (`YYYY-MM-DD`).

- The asset page and the optional list column show when a licence ends within 30
  days or has ended.
- The job `core:license-notices` runs every hour. It sends one notification 30 days
  before the end and one after it to all administrators and to the user who uploaded
  the file, if that user may still view it. A changed date starts again.
- The file itself stays online. Replace or remove it yourself; **Dependencies** shows
  where it is used.

## Duplicates

The server compares the checksum of the content, so the name does not matter. After
an upload the studio reports files that already exist, and the asset page links
them. The upload is never refused and nothing is deleted or merged. Files in folders
that you may not view are not mentioned.

## Find content to review

Administrators can sort **Linked** in both the asset and object grids. Click once
to see **No** first or again for **Yes** first. Sorting runs before pagination.
For a saved column layout, enable **Linked** in the column picker. Asset
folders show a dash and sort last. A folder link does not individually link
each file inside it.

The check covers incoming relations across sites, published object relations,
document asset links, editable asset IDs and registered brick references in
drafts and live content. A **No** means that no direct link was found in these
sources. Check dependencies, folder galleries, custom templates, controllers,
external URLs and bundle queries before deleting. An object listed by class
or a file loaded by path can still be in use. This column never deletes content
and the usual deletion checks still run.

Studio requests use `sort=linked&dir=asc` on `/assets/grid` (row field
`usage.linked`) and `order=grid_linked%20asc` on `/objects/grid` (row field
`grid_linked`). These indicators are null or absent for restricted users.

## Storage and cleanup

In **System settings → Storage**, administrators can select **Measure storage**
to scan local storage across sites. Files include versions and other stored
files outside the two preview directories. Uploads and temporary files cover
recognized work files. Expired bytes and previews to review are subsets.
The review figure includes image caches whose asset is missing and video
files or posters without a current storage reference. Measurement never
removes files.

The hourly `core:storage-cleanup` job is enabled by default. Settings managers
can disable it with `storage.cleanup_enabled`. Chunk sessions must have an
owner and both the directory and all recognized files must have been idle for
24 hours. Unknown entries prevent session removal. Assembly files, unfinished
ZIP builds and video work files also expire after 24 hours. Completed ZIP
downloads expire after 30 minutes and are also swept before a new ZIP build.
The scheduled sweep reads up to 128 directory entries at a time, including
inside chunk sessions. It checks for cancellation between batches and files.
The scheduler requests cancellation after ten minutes. Remaining eligible
files can be processed on the next run. This job leaves originals, versions,
recycle bin contents and preview directories
alone. Image preset edits still refresh affected renditions through the
thumbnail generator.

Old versions follow the settings under **Settings → Versions**: the newest
versions and everything younger than the given days stay. The hourly version
cleanup deletes the rest and frees its space, but never an uploaded original, see
[deployment](deployment.md#configuration).

### Manual cleanup

The separate CLI command can remove stored files, including orphaned binaries.
Back up the database and storage, stop writers and review the dry run before
applying it. Files of trash entries are kept. Check any files used outside the
CMS.


```bash
tonkago assets cleanup-orphans           # lists files without an entry
tonkago assets cleanup-orphans --apply   # deletes them
```

## For bundles

`bundle.ImageAssetHost` edits images, `bundle.ImageImportHost` and
`bundle.VideoImportHost` import media with copyright, see
[bundles.md](bundles.md#importing-images-bundleimageimporthost).

## Folder columns

In an asset or document folder, switch to **List** and choose **Columns**.
Select the columns and their order, then save. Each folder has its own
layout and tile/list preference in your profile. Double-check the folder
before resetting its layout. Reset affects only that layout. Object folders
inherit the class layout until you save an override for that folder and
class. Column widths are local to the current browser and user.

## Filter and edit several assets

**Filter** in the asset list narrows the rows by type, tag, modification
date and missing information. **Missing information > Alternative text**
finds files without an alternative text in any language. Name the criteria
to save them in your profile. **Licence** finds files whose licence has ended or ends
within 30 days, **Only duplicates** groups files with the same content. See [data objects](data-objects.md#filter-and-edit-several-objects)
for saved filters.

In the list view, select rows and choose **Edit** to set the title,
alternative text, SEO description, copyright or licence, or to add or remove a tag.
Other languages and all other metadata stay unchanged. Locked assets and
assets without the save right are reported and skipped.

The grid API accepts `tag`, `missing` (`title`, `alt`, `copyright`
or `license`), `license` (`expired` or `soon`), `duplicates=true`,
`updated_from` and `updated_to` (`YYYY-MM-DD`, inclusive, in the time zone
of the database). `POST /assets/bulk` changes up to 100 assets with
`action` `set`, `add_tag` or `remove_tag`.

## Folder contents

The asset grid lists direct children of the selected folder. Open a
subfolder to view its files. Use file uploads and individual or ZIP
downloads to transfer assets.
The grid API accepts `parent_id`, requires list permission on that folder
and checks row visibility. Without this parameter the grid is global.
