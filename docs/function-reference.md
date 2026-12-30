# Function reference

Every function for templates and controllers with a one-line example. A test compares
this page with the code, so a new function cannot be released without an entry.

| Where | Section |
|---|---|
| Page, layout and email templates | [Document](#document), [Editables](#editables), [Assets](#assets), [Objects](#objects), [Other documents](#other-documents), [Translations](#translations), [Trees](#trees), [Global functions](#global-functions) |
| Brick templates | [Bricks](#bricks) |
| Forms in templates | [Form](#form) |
| Go | [Page action](#page-action), [Form action](#form-action), [Brick action](#brick-action), [Brick form](#brick-form) |

Inside `range` and `with` the dot changes. Write `$.Doc` there to reach the document.
The other values of a template, such as `.Navigation`, are described under
[Template root data](template-helpers.md#template-root-data).

## Document

| Call | Result |
|---|---|
| `{{ .Doc.T "read_more" }}` | Translated text, optional with domain and placeholders. See [Translations](#translations) |
| `{{ .Doc.Property "color" }}` | [Property](properties.md) of the page, inherited values included |
| `{{ if .Doc.Editmode }}…{{ end }}` | True while the page is edited in Studio |
| `{{ .Doc.Path 42 }}` | Current address of a document as a path, empty for an unknown ID |
| `{{ .Doc.URL 42 }}` | The same with scheme and domain |
| `{{ .Doc.SiteURL "/contact" }}` | Address with scheme and domain of the current website |
| `{{ .Doc.Website "phone" }}` | [Website setting](documents.md#multiple-websites): text, path of the document or address of the asset |
| `{{ .Doc.WebsiteURL "imprint" }}` | Website setting as an address with scheme and domain |
| `{{ .Doc.WebsiteID "logo" }}` | ID of the element in a website setting, 0 for text settings |
| `{{ .Doc.Query "q" }}` | Query parameter of the request |
| `{{ .Doc.Route "news_detail" (dict "id" 5) }}` | Path of a [named route](routes.md) |
| `{{ .Doc.RouteURL "news_detail" (dict "id" 5) }}` | The same with scheme and domain |
| `{{ .Doc.RouteName }}` | Name of the route that matched the request |
| `{{ .Doc.RouteParam "id" }}` | One placeholder value of this route |
| `{{ range $name, $value := .Doc.RouteParams }}…{{ end }}` | All placeholder values of this route |
| `{{ $p := .Doc.Paginate (slice 1 2 3) 12 }}` | One page of a list as `$p.Items` with `$p.Pager` |
| `{{ $pager := .Doc.Pager 240 24 }}` | Page links for a total and a page size. See [pagination](template-helpers.md#routes-request-values-and-pagination) |
| `{{ .Doc.Number 1234.5 2 }}` | `1.234,50` in German, `1,234.50` in English |
| `{{ .Doc.Money 1234.5 "CHF" }}` | Amount with currency in the form of the language |
| `{{ .Doc.Percent 0.075 1 }}` | `7,5 %` |
| `{{ .Doc.Quantity 2.5 "kg" 2 }}` | Value with unit. Also takes a quantity field and converts units |
| `{{ range .Doc.Bricks "content" }}…{{ end }}` | Bricks placed in an area with `ID`, `Type` and `Data` |
| `{{ $brick := .Doc.BrickByID "b1797262746333607" }}` | One placed brick |

For the `<head>` and the end of a layout:

| Call | Result |
|---|---|
| `{{ .Doc.SeoHead }}` | Description, canonical address, robots and social media tags. The layout prints the `<title>` itself |
| `{{ .Doc.LayoutStyles "main" }}` | Stylesheets of the site build and the placed bricks. `"no-brick-css"` as a second value leaves out the styles of the bricks |
| `{{ .Doc.LayoutScripts "main" }}` | Scripts of the site build and the placed bricks |
| `{{ range .Doc.BrickCSS }}…{{ end }}` | Addresses of the brick styles for your own tags |
| `{{ range .Doc.BrickScripts }}…{{ end }}` | Addresses of the brick scripts for your own tags |

## Editables

Options and stored values: [editables.md](editables.md).

| Call | Result |
|---|---|
| `{{ .Doc.Editable.Input "headline" }}` | Single-line text |
| `{{ .Doc.Editable.Textarea "intro" }}` | Multi-line text |
| `{{ .Doc.Editable.Wysiwyg "body" }}` | Formatted text |
| `{{ .Doc.Editable.Image "hero" (dict "thumbnail" "hero") }}` | Image |
| `{{ .Doc.Editable.Link "cta" (dict "class" "button") }}` | Link |
| `{{ $link := .Doc.Editable.LinkData "cta" }}` | Parts of a link for your own markup |
| `{{ .Doc.Editable.LinkedImage "hero" "cta" }}` | Image wrapped in a link |
| `{{ .Doc.Editable.Select "color" (dict "store" (slice (slice "light" "Light"))) }}` | Choice for the template |
| `{{ .Doc.Editable.Multiselect "topics" (dict "store" (slice (slice "food" "Food"))) }}` | Several choices |
| `{{ .Doc.Editable.Checkbox "featured" }}` | Yes or no |
| `{{ .Doc.Editable.Date "event_date" }}` | Date |
| `{{ .Doc.Editable.Numeric "seats" }}` | Number |
| `{{ .Doc.Editable.Video "trailer" }}` | Video |
| `{{ .Doc.Editable.PDF "brochure" }}` | PDF |
| `{{ .Doc.Editable.Embed "film" }}` | YouTube, Vimeo or Dailymotion |
| `{{ .Doc.Editable.Snippet "footer" }}` | Snippet |
| `{{ .Doc.Editable.Renderlet "product_teaser" }}` | Another document or object |
| `{{ with .Doc.Editable.Relation "teaser" }}{{ .Label }}{{ end }}` | Target of a relation |
| `{{ range .Doc.Editable.Relations "links" }}{{ .Label }}{{ end }}` | Targets of several relations |
| `{{ $films := .Doc.Editable.Block "films" (dict "max" 12) }}` | Repeated group of fields |
| `{{ .Doc.Editable.Area "content" (dict "limit" 5) }}` | Area for bricks |
| `{{ .Doc.Editable.Brick "image" (dict "asset_id" "7") }}` | One fixed brick |
| `{{ .Doc.Editable.Custom "core/table" "prices" }}` | Any type by its key |
| `{{ .Doc.Editable.Value "color" }}` | Stored value without markup, for example of a checkbox in a condition |

## Assets

Missing assets give an empty result and never an error. Details: [assets.md](assets.md).

| Call | Result |
|---|---|
| `{{ .Doc.Asset.Image 42 "card" (dict "class" "rounded") }}` | Finished responsive image |
| `{{ .Doc.Asset.URL 42 }}` | Address of the original file |
| `{{ $thumb := .Doc.Asset.Thumbnail 42 "card" }}` | Thumbnail: `$thumb.URL`, `$thumb.Media "(max-width: 600px)"`, `$thumb.HTML (dict "alt" "…")` |
| `{{ $video := .Doc.Asset.VideoThumbnail 12 "poster" }}` | Video versions: `$video.URL`, `$video.Poster`, `$video.HTML` |
| `{{ $asset := .Doc.Asset.ByID 42 }}` | One asset |
| `{{ $asset := .Doc.Asset.ByPath "/gallery/hero.jpg" }}` | One asset by path |
| `{{ range .Doc.Asset.Children 5 "image" }}…{{ end }}` | Assets directly in a folder, optionally of one type |
| `{{ range .Doc.Asset.Descendants 5 }}…{{ end }}` | Assets of a folder and its subfolders |
| `{{ range .Doc.Asset.List "7,8" }}…{{ end }}` | Assets of an asset list field or of IDs separated by commas |
| `{{ range .Doc.Asset.Images "7,8" }}{{ . }}{{ end }}` | Finished images of the same lists, or of a folder with `(dict "folderID" 5)` |

## Objects

Only published objects. Details: [data-objects.md](data-objects.md).

| Call | Result |
|---|---|
| `{{ $list := .Doc.Object.List "news" (dict "per_page" 9 "order" "updated_at desc") }}` | Page of a class: `$list.Items`, `$list.Total`, `$list.Pager.Render`. All options: [object listings](template-helpers.md#docobject--published-object-listings) |
| `{{ with .Doc.Object.ByID 7 }}{{ .Data.title }}{{ end }}` | One object |
| `{{ with .Doc.Object.ByPath "/news/opening" }}{{ .Localized "title" }}{{ end }}` | One object by path. `Localized` reads a field in the language of the page |

## Other documents

| Call | Result |
|---|---|
| `{{ with .Doc.Document.ByID 42 }}{{ .Title }}{{ end }}` | One document |
| `{{ with .Doc.Document.ByPath "/en/about" }}{{ .Title }}{{ end }}` | One document by path |
| `{{ range .Doc.Document.Children 42 }}{{ .NavName }}{{ end }}` | Direct children |
| `{{ range .Doc.Document.Descendants 42 }}{{ .NavName }}{{ end }}` | All levels, up to 1,000 documents |
| `{{ range .Doc.Document.Translations }}{{ .Language }}{{ end }}` | Language versions of the page, including itself. See [language switcher](documents.md#public-language-switcher) |
| `{{ .Doc.Document.Snippet 42 }}` | Published snippet |

## Translations

Details: [translations.md](translations.md).

| Call | Result |
|---|---|
| `{{ .Doc.T "read_more" }}` | Text of the domain `messages` |
| `{{ .Doc.T "read_more" "shop" }}` | Text of another domain |
| `{{ .Doc.T "Page {page} of {total}" (dict "page" 2 "total" 6) }}` | Text with placeholders |
| `{{ .Doc.Translation.Translate "read_more" "shop" }}` | Long form of `.Doc.T` |
| `{{ .Doc.Translation.T "read_more" }}` | Older form for the domain `messages` only |

## Trees

`.Doc.Tree.Documents`, `.Doc.Tree.Assets` and `.Doc.Tree.Objects` have the same
functions. Controllers use `c.Tree`. Details: [trees.md](trees.md).

| Call | Result |
|---|---|
| `{{ with .Doc.Tree.Documents.ByID 42 }}{{ .Label }}{{ end }}` | One element |
| `{{ with .Doc.Tree.Assets.ByPath "/gallery" }}{{ .Label }}{{ end }}` | One element by path |
| `{{ with .Doc.Tree.Documents.Property "menu_root" }}{{ .Label }}{{ end }}` | Element of a property |
| `{{ with .Doc.Tree.Documents.Parent 42 }}{{ .Label }}{{ end }}` | Parent |
| `{{ range .Doc.Tree.Documents.Children 42 }}{{ .Label }}{{ end }}` | Direct children |
| `{{ range .Doc.Tree.Documents.Descendants 42 }}{{ .Label }}{{ end }}` | All levels |
| `{{ range .Doc.Tree.Documents.Siblings 42 }}{{ .Label }}{{ end }}` | Other children of the same parent |
| `{{ if .Doc.Tree.Documents.HasChildren 42 }}…{{ end }}` | Whether there are children |
| `{{ $menu := .Doc.TreeOptions "label" false 20 "" true }}` | Sort key, descending, limit, type and navigation as the last value of the lists |

## Global functions

The value comes last, so the functions can be chained: `{{ "3.14159" | round 2 }}`.
Go adds its own, such as `len`, `index`, `eq`, `and` and `printf`.

| Call | Result |
|---|---|
| `{{ $options := dict "class" "button" }}` | Dictionary for options |
| `{{ $ids := slice 7 8 }}` | List |
| `{{ if contains "blue sky" "sky" }}…{{ end }}` | Whether a text contains another |
| `{{ upper "abc" }}` | `ABC` |
| `{{ lower "ABC" }}` | `abc` |
| `{{ trim "  abc  " }}` | `abc` |
| `{{ default "Untitled" "" }}` | Fallback for an empty value |
| `{{ join ", " (slice "a" "b") }}` | `a, b` |
| `{{ split "," "a,b" }}` | List of the parts |
| `{{ replace "a" "b" "banana" }}` | `bbnbnb` |
| `{{ hasPrefix "/en" "/en/about" }}` | `true` |
| `{{ hasSuffix ".pdf" "plan.pdf" }}` | `true` |
| `{{ regexMatch "^[0-9]+$" "123" }}` | `true` |
| `{{ regexFind "[0-9]+" "No. 42" }}` | `42` |
| `{{ regexReplace "[0-9]+" "#" "No. 42" }}` | `No. #` |
| `{{ truncate 12 "Fresh bread daily" }}` | `Fresh bread…` |
| `{{ slugify "Größe & Übung" }}` | `groesse-uebung` |
| `{{ nl2br "one\ntwo" }}` | `one<br>two` |
| `{{ add 2 3 }}` | `5`, whole numbers only |
| `{{ sub 5 3 }}` | `2`, whole numbers only |
| `{{ mul 2.5 4 }}` | `10` |
| `{{ div 4 10 }}` | `2.5`, the divisor comes first |
| `{{ mod 3 10 }}` | `1`, the divisor comes first |
| `{{ round 2 3.14159 }}` | `3.14` |
| `{{ floor 2.7 }}` | `2` |
| `{{ ceil 2.1 }}` | `3` |
| `{{ abs -4 }}` | `4` |
| `{{ min 3 7 }}` | `3` |
| `{{ max 3 7 }}` | `7` |
| `{{ inky "<spacer size=\"16\"></spacer>" }}` | [Inky](template-helpers.md#inky-email-markup-optional) markup as email tables |

Projects add their own with
[`WithTemplateFuncs`](template-helpers.md#custom-project-helpers-outside-corestudio).

## Bricks

In a brick template `.Doc` belongs to the brick. These calls work as on a page, and
`.Doc.Editable` reads the fields of the brick:

`.Doc.T`, `.Doc.Translation`, `.Doc.Property`, `.Doc.Editable`, `.Doc.Asset`,
`.Doc.Object`, `.Doc.Tree`, `.Doc.TreeOptions`.

`.Doc.Editable` has no `Area`, `Block` and `Brick` here. The other values of a brick
template, such as `.Action` and `.BrickID`, are listed under
[Data in the brick template](controllers.md#data-in-the-brick-template).

## Form

For forms from `c.Form`. Page and brick templates use the same calls. Details:
[forms.md](forms.md).

| Call | Result |
|---|---|
| `{{ .Form.Render }}` | Whole form |
| `{{ .Form.Start }}` | Opening tag, protection fields and messages |
| `{{ .Form.Field "email" }}` | Field with label, help and error |
| `{{ .Form.Submit }}` | Button |
| `{{ .Form.End }}` | Bot protection and closing tag |
| `{{ .Form.Label "email" }}` | Only the label |
| `{{ .Form.Widget "email" }}` | Only the control |
| `{{ .Form.Help "email" }}` | Only the help text |
| `{{ .Form.FieldError "email" }}` | Only the error as markup |
| `{{ $f := .Form.Parts "email" }}` | All parts and the state of a field |
| `{{ .Form.Error "email" }}` | Error as text |
| `{{ .Form.Value "email" }}` | Entered value |
| `{{ with .Form.Get "newsletter" }}{{ .Render }}{{ end }}` | One of several forms, pages only |
| `{{ if .Form.Has "newsletter" }}…{{ end }}` | Whether a form exists, pages only |
| `{{ if .Form.HasErrors }}…{{ end }}` | Whether the submission failed, pages only |
| `{{ if .Form.Failed }}…{{ end }}` | Whether the submission failed, bricks only |
| `{{ .Form.Hidden }}` | Protection fields for a form written by hand, bricks only |

## Page action

`func (News) Show(c *site.Context) error`. Details: [controllers.md](controllers.md).

| Call | Result |
|---|---|
| `c.Set("news", items)` | Value for the template as `.Controller.news` |
| `c.Render(site.Vars{"news": items})` | Shows the page with these values |
| `c.RenderView("site/documents/list.html")` | Shows another template |
| `c.Layout("site/layouts/landing.html")` | Uses another layout |
| `c.Vars()` | Values set so far |
| `c.Redirect("/en")` | Temporary redirect |
| `c.RedirectPermanent("/en")` | Permanent redirect |
| `c.NotFound()` | 404 page |
| `c.Status(410)` | Status of the response |
| `c.Header("X-Robots-Tag", "noindex")` | Header of the response |
| `c.Param("slug")` | Placeholder or query parameter |
| `c.ParamInt("id")` | The same as a whole number |
| `c.Pager(total, 20)` | Page links |
| `c.T("read_more", "shop")` | Translated text, the key if it is missing |
| `c.Text("headline")` | Text of an editable |
| `c.Editable("featured")` | Stored data of an editable. See [reading values](editables.md#reading-values-in-a-controller) |
| `c.Brick("b17")` | One placed brick with its values |
| `c.AssetURL(product.Data["manual"])` | Address of a file |
| `c.ThumbnailURL(42, "card")` | Address of a thumbnail |
| `c.Form(contactForm())` | Shows a form |
| `c.Emit("order.paid", map[string]any{"order": id})` | Sends an [event](events.md#own-events-from-controllers) |

Values of the request:

| Field | Content |
|---|---|
| `c.Document` | Page: `ID`, `Key`, `Path`, `Type`, `Template`, `Language`, `Title`, `Description`, `NavName`, `Property("color")` |
| `c.DocumentID`, `c.Path`, `c.Language`, `c.SiteKey` | Page and website in short |
| `c.Query` | All query parameters |
| `c.Params` | Fixed parameters of the registration |
| `c.ControllerKey` | Key of the running controller |
| `c.Preview` | True in Studio, where content cannot be changed |
| `c.Objects` | Objects: `List`, `ByID`, `ByPath`, `Create`, `Update`, `Replace`, `Publish`, `Unpublish`, `Delete`, `EnsureFolder` |
| `c.Assets` | Files: `ByPath`, `Create`, `Update`, `Replace`, `Delete` |
| `c.Documents` | Pages: `ByPath`, `Create`, `Update`, `Publish`, `Unpublish`, `Delete` |
| `c.Tree` | [Trees](#trees) |
| `c.Editables`, `c.Bricks` | All editables and placed bricks |
| `c.Flows` | Running [form flows](forms.md#multi-stage-forms-flow) of the visitor |
| `c.Translate` | Like `c.T`, but returns an error |
| `c.Response`, `c.AssetLink` | Used by the calls above |

Rules and options such as `site.UniqueKey()`:
[Create, change and delete content](controllers.md#create-change-and-delete-content).

## Form action

`func (Contact) ShowSubmit(c *site.FormContext) error`. Details: [forms.md](forms.md).

| Call | Result |
|---|---|
| `c.Handle(contactForm())` | Checks and processes a form definition completely |
| `c.Posted("newsletter")` | Whether this form was sent, for pages with several forms |
| `c.Field("email")` | Submitted value without surrounding spaces |
| `c.Fail("email", "Please enter an email address.")` | Error at a field, the form is shown again |
| `c.Failed()` | Whether there are errors |
| `c.Flash("Thank you.")` | Message after the redirect |
| `c.RedirectTo("/thanks")` | Local page after success |
| `c.SetFlow("checkout", id)` | Object of a flow in your own logic, 0 ends the flow |
| `c.Result()` | Errors, message and redirect collected so far |
| `c.Locale()` | Language and translations for form functions |
| `c.T("thanks", "shop")` | Translated text |
| `c.Text("headline")` | Text of an editable of the page |
| `c.Editable("recipient")` | Stored data of an editable |
| `c.Brick("b17")` | One placed brick with its values |
| `c.Emit("contact.sent", nil)` | Sends an event |

Values of the request:

| Field | Content |
|---|---|
| `c.Values`, `c.Files` | Submitted values and uploads |
| `c.Objects`, `c.Assets`, `c.Documents` | Read, create, change and delete content as in the page action |
| `c.Email` | Sends [email documents](emails.md) |
| `c.Newsletter` | Newsletter consents |
| `c.Document`, `c.DocumentID`, `c.Path`, `c.Language`, `c.SiteKey` | Page and website |
| `c.RequestPath` | Address the form was sent to |
| `c.Params`, `c.ControllerKey` | Registration |
| `c.Editables`, `c.Bricks`, `c.Flows` | As in the page action |
| `c.Guard`, `c.Translate`, `c.TranslateIn` | Used by `c.Handle` and `c.T` |

## Brick action

`func(c *site.BrickContext) (site.Vars, error)`. Details:
[Brick action](controllers.md#brick-action-go-logic-before-the-template).

| Call | Result |
|---|---|
| `c.Text("limit")` | Text of a field or setting |
| `c.T("read_more", "shop")` | Translated text |
| `c.Form(signupForm())` | Shows a form in the brick |
| `c.Type`, `c.Data` | Key and stored values of the brick |
| `c.Language`, `c.Editmode` | Language of the page, true in Studio |
| `c.Tree` | [Trees](#trees) |
| `c.Translate`, `c.Response` | Used by the calls above |

## Brick form

`func(c *site.BrickFormContext) error`. It has everything of the
[form action](#form-action), and in addition:

| Call | Result |
|---|---|
| `c.Setting("topic")` | Field or setting of the brick, set in Studio and not by the visitor |
| `c.SettingElement("target")` | Type and ID of an element setting |
| `c.Brick` | The submitting brick with `ID`, `Type`, `Area` and `Data` |
