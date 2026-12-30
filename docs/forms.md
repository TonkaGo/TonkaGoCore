# Forms (`site/form`)

Define forms in a Go controller. Core handles the following tasks.

- rendering in the template;
- pre-validation in the browser and validation on the server;
- bot protection;
- file uploads;
- optional: create or update an object, send out emails with placeholders, run hooks.

All texts may be translation keys.

Full example with almost all options: `controllers/contact.go` + `templates/site/documents/contact.html` in the demo project.

## Short example

```go
import (
	"github.com/TonkaGo/TonkaGoCore/site"
	"github.com/TonkaGo/TonkaGoCore/site/form"
)

type Contact struct{ site.Controller }

func contactForm() *form.Definition {
	return form.New("contact").
		Text("name", form.Label("form.contact.name"), form.Required(), form.Autocomplete("name")).
		Email("email", form.Label("E-Mail"), form.Required()).
		Select("topic", form.Choices("support", "Support", "sales", "Sales"), form.Required()).
		Textarea("message", form.Required(), form.MinLen(10)).
		File("cv", form.Accept("pdf"), form.MaxSize(5<<20), form.ToAsset("/Formulare/{form}/{year}")).
		Checkbox("privacy", form.Label("I accept the privacy policy"), form.Required(), form.MapTo("-")).
		SaveObject("contact_request", "/Formulare/Kontakt/{year}", form.KeyFrom("name")).
		Mail(form.Mail{Document: "/emails/anfrage", To: []string{"office@example.com"}, ReplyToField: "email", Attach: []string{"cv"}}).
		Mail(form.Mail{Document: "/emails/danke", ToField: "email"}).
		Flash("form.contact.thanks").
		Redirect("/danke")
}

// GET: Prepare the form.
func (Contact) Contact(c *site.Context) error { return c.Form(contactForm()) }

// POST: checking and processing.
func (Contact) ContactSubmit(c *site.FormContext) error { return c.Handle(contactForm()) }
```

```html
{{ .Form.Render }}
```

Without your own design, `{{ .Form.Render }}` is sufficient for your own layout:

```html
{{ .Form.Start }}
  <div class="grid">{{ .Form.Field "name" }}{{ .Form.Field "email" }}</div>
  {{ .Form.Field "message" }}
  {{ .Form.Submit }}
{{ .Form.End }}
```

- `Start` outputs `<form>`, the CSRF token, the success message and the error box.
- `End` issues honeypot, JS token and Captcha widget, then `</form>`.
- Multiple forms on one page: `{{ with .Form.Get "newsletter" }}{{ .Render }}{{ end }}`.
- `.Form.Has "name"`, `.Form.Error "feld"` and `.Form.Value "feld"` are also available.

### Rendering individual fields

`Field` delivers label, input, help and errors in a block. For a completely separate markup, there are the parts one by one (such as `form_label` and `form_widget` in Symfony):

```html
{{ .Form.Start }}
  <div class="row">
    {{ .Form.Label "email" }}
    {{ .Form.Widget "email" }}
    {{ .Form.Help "email" }}
    {{ .Form.FieldError "email" }}
  </div>
{{ .Form.End }}
```

Or everything in a variable, with state for the classes:

```html
{{ $f := .Form.Parts "email" }}
<div class="my-field {{ if $f.Invalid }}has-error{{ end }}">
  {{ $f.Label }}
  <div class="my-input">{{ $f.Widget }}</div>
  {{ $f.Help }}{{ $f.Error }}
</div>
```

| Particle | Content |
|---|---|
| `Label` | the `<label for=…>` (for radio/checkboxes a `<span class="tonkago-form-label">`) |
| `Widget` | `input`, `select`, `textarea` or the list of selection options; for a single checkbox only the checkbox |
| `Help` | The help text, empty without help |
| `Error` / `FieldError` | the error paragraph; also empty output, the browser check fills it |
| `ID`, `Name`, `Kind`, `Class`, `Required`, `Invalid`, `Value` | only in `Parts`: Id of input, field name, type, wrapper classes of `Field`, duty, error state, current value |

`Label`, `Widget`, `Help` and `FieldError` are also available per form (`{{ (.Form.Get "newsletter").Widget "email" }}`). The parts retain their ARIA link (`aria-describedby`) and the client check. An unknown field name results in empty output (`Parts`: `nil`).

Use the same form definition for GET and POST. Calling `contactForm()` for each request keeps field names, validation and submission behavior in sync.

## Fields

| Methodology | HTML | Post-validation value |
|---|---|---|
| `Text`, `Tel`, `URL`, `Textarea`, `Hidden` | input/textarea | `string` |
| `Email` | `type=email` | `string` (exactly one address, ≤254 characters) |
| `Number` | `type=number` (comma allowed) | `float64` |
| `Date` | `type=date` | `string` `YYYY-MM-DD` |
| `Time` | `type=time` | `string` in 24-hour `HH:MM` format |
| `DateTimeLocal` | `type=datetime-local` | `string` in `YYYY-MM-DDTHH:MM` format |
| `Select`, `Radio` | select / fieldset | `string` (only permitted values) |
| `Checkbox` | Single checkbox | `bool` |
| `Checkboxes` | fieldset | `[]string` (only allowed values, no duplicates) |
| `File` | `type=file` | `[]form.File` |
| `Custom` | [own field type](#own-field-types) | `string`, `float64` or `bool` |

`form.Choices("wert", "Beschriftung", …)` generates the selection.

Field options:

| Option | Effects |
|---|---|
| `Label`, `Placeholder`, `Help` | Texts (translation key or plain text) |
| `Required()` | Mandatory field |
| `MinLen(n)`, `MaxLen(n)` | Standard maximum: 500 characters, in the case of Textarea 10 000 |
| `Min(x)`, `Max(x)` | Number range |
| `Pattern(regex, meldung)` | Regex, which must meet the whole value (Go-RE2, same expression in the browser) |
| `Check(func(any) string)` | own check; a non-empty return value is the error message |
| `SameAs("feld")` | must correspond to the other field (password or e-mail confirmation); error code `same_as` on the confirming field |
| `MinDate(d)`, `MaxDate(d)` | Date limits for `Date` (`"2026-01-31"` or `"today"`); also as `min`/`max` on the date field, codes `min_date`/`max_date` |
| `Message(code, text)` | own message for an error code, e.g. `min_len` |
| `Default(v)` | Starting value |
| `MapTo("feld")` | Name of the object field; `"-"` = do not save |
| `Autocomplete`, `Class` | HTML attributes |
| `Width(n)` | Width in a [grid of 12 columns](#fields-side-by-side) |
| `Accept`, `MaxSize`, `MaxFiles`, `ToAsset` | only for file fields, see below |

### Validation and error messages

Each rule is checked **in the browser and on the server**. The server decides, the browser check is only convenience. An input that slips in the browser is still rejected when submitted and the form with the values and errors is displayed again.

```go
form.New("signup").
	Text("name", form.Required(), form.MinLen(2), form.MaxLen(60)).
	Email("email", form.Required()).
	Text("email2", form.SameAs("email"), form.Message("same_as", "The addresses do not match.")).
	Number("menge", form.Min(1), form.Max(99)).
	Text("plz", form.Pattern(`\d{4}`, "Bitte eine vierstellige PLZ angeben.")).
	Date("start", form.MinDate("today")).
	Text("code", form.Check(func(v any) string {
		if strings.HasPrefix(v.(string), "X") { return "" }
		return "The code must start with X."
	}))
```

- **mandatory, length, number range, regex, date, selection, e-mail, URL, telephone** are built-in. Own rules go over `Check`, dependencies between fields over `SameAs` or a `Before` hook.
- **Advertisement:** Each field has its error paragraph (`.Form.Field` or `.Form.FieldError "name"`, ARIA linked, `is-invalid` on the wrapper). Above the form is a message `role="alert"` ("Check the marked fields.") with all errors. The browser shows the same text when typing and submitting.
- **Texts:** Built-in message codes: `required`, `email`, `url`, `tel`, `number`, `date`, `min_len`, `max_len`, `min`, `max`, `min_date`, `max_date`, `pattern`, `choice`, `same_as`, `invalid` (de, en, fr, it, es). `Message(code, text)`, per form with `Messages(map)` or for the entire site via translation `form.<code>` (Domain) `messages`). `{n}` represents the validation limit.
- A separate error from a hook or controller: `c.Fail("feld", "Text")`.

On the server side, it also applies:

- Values are trimmed; control characters are rejected.
- A field must have only one value (except `Checkboxes`).
- Line breaks are standardized.

The browser checks the same rules (`/_tonkago/forms.js`) in advance. The server remains decisive.

## Processing (`c.Handle`)

1. A detected bot gets an apparent response to success, nothing is processed.
2. Validate. If there are errors, the form will reappear with the inputs and messages, and file fields will have to be re-selected.
3. `Before` hooks. `s.Fail(feld, meldung)` cancels. A hook may change `s.Values` or set `s.SkipObject` or `s.SkipMails`.
4. File fields with `ToAsset` are stored as assets.
5. `SaveObject` creates an object. `site.WithObject(id)` instead updates an existing, published object.
6. Mails are sent.
7. `After` hooks run, e.g. for logging, CRM or webhooks.
8. Flash message and redirect (only local paths). Without `Redirect` it goes back to the page.

`form.Submission` offers:

- `String(name)`, `Bool(name)`, `Files(name)`;
- `Values` (map);
- `Language`;
- `ObjectID` and `ObjectPath` (after storage);
- `MailData` (additional placeholders);
- `Flash` and `Redirect` (overwriteable in hooks).

`Check()` checks the definition. Errors therefore appear at the first call and not only at one submission.

- mail without document or recipient;
- `ToField`, which is not an email field;
- `Attach` referring to a field that is not a file field;
- external redirect;
- unknown `KeyFrom` field.

### Redirection depending on the result

- **Success:** `Redirect("/danke")`. In a `After` hook, the landing page can be set depending on the values: `s.Redirect = "/angebot"` (only local paths).
- **Error:** By default, the form will appear again, with the inputs and the messages. `OnError("/fehler")` Instead, it goes to one page, which applies to field errors, bot checks and processing errors (e.g. mailing), and the message is given as a flash; the input is lost.

### Multi-stage forms (flow)

Use a shared flow name to let consecutive pages update one draft object.

```go
// Page /anfrage/1
form.New("lead-1").Flow("lead").
	Text("name", form.Required()).
	SaveObject("lead", "/Leads/{year}").          // submits the draft
	Redirect("/anfrage/2")

// Page /anfrage/2
form.New("lead-2").Flow("lead", form.RequireFlow("/anfrage/1")).
	Number("budget", form.Required()).
	Redirect("/anfrage/3")

// Page /anfrage/3 (last step)
form.New("lead-3").Flow("lead", form.RequireFlow("/anfrage/1"), form.PublishOnFinish()).
	Textarea("note").
	Mail(form.Mail{Document: "/emails/lead", To: []string{"office@example.com"}}).
	Redirect("/danke")
```

- The first step creates the object as an **unpublished draft**. Each further step adds to its fields (same mapping as in `SaveObject`, `MapTo`).
- Subsequent steps are preset with the stored values when called; “Back” to an earlier page works.
- `PublishOnFinish()` publishes the draft at the end, `FinishFlow()` ends the flow without publishing.
- `RequireFlow(start)`: Whoever calls a following page without running sequence (linked directly or expired) lands on the first page; when sending with the message `flow_expired`.
- Placeholders in mails only see the values of the current step. For all values: `Mail.Data` or `s.MailData` put in a hook.

**Security:** The object ID is never in the page or in a form field. The server remembers it in a signed HttpOnly cookie (`tonkago-flow`, 6 hours from the last step, max. 5 parallel sequences per visitor), so no one can read or overwrite another visitor's draft by changing an ID. Your own multi-step logic in the controller uses the same via `c.Flows[name]` (GET and POST) and `c.SetFlow(name, id)` (POST).

### Create an object

`SaveObject(klasse, ordner, opts…)`:

- Folders: placeholders `{form}`, `{year}`, `{month}`, `{day}` (applies also to `ToAsset`).
- Key: from `KeyFrom(felder…)`, e.g. `muster-max`. Without `KeyFrom`, `form-JJJJMMTT-HHMMSS` applies. The key is made unique if necessary.
- Status: unpublished. `Publish()` saves the object published.
- Fields: Form field = Object field, renamable with `MapTo`.
- File fields: the asset ID, or a list of IDs at `MaxFiles > 1`.

The class must exist and know the fields, and unknown fields reject object validation.

Pre-occupation from an object: `c.Form(def, site.WithObject(id))` reads only published objects. `site.WithValues(map)` occupies fields directly, for example from query parameters.

### Email and placeholders

`form.Mail` refers to an email document from the studio, via the path (`Document`) or the ID (`DocumentID`).

| Field | Description |
|---|---|
| `To`, `Cc`, `Bcc` | Without `To` and `ToField`, the address “To” of the e-mail document applies |
| `ToField` | Address from an email field (confirmation to the visitor) |
| `ReplyToField` | Answers are sent to the entered address |
| `If` | Send mail only if the `true` function delivers (e.g. checkbox “Copy to me”) |
| `Attach` | Uploads of these file fields as an attachment (together max. 20 MB) |
| `Data` | Fixed additional placeholders |
| `Optional` | A failed mail is only logged, the visitor still sees the success message. For submissions that are stored anyway |

In the subject and text of the e-mail document, `{{ name }}` is replaced. In the studio, the button "placeholder" of the Wysiwyg toolbar inserts a placeholder.

Available placeholders:

- Each field name shows the label of the selection, yes/no or the file name with size.
- `all_fields`: Table of all fields.
- `form`, `date`, `page`, `page_path`, `object_id`, `object_path`.
- Everything from `Mail.Data` and `Submission.MailData`.

Values are HTML-escaped. Unknown names become empty. In the template of the mail document, the values are `.Data.<name>`.

## File uploads

```go
File("anhang",
	form.Label("Attachment"),
	form.Accept("pdf", "jpg", "png"),   // Standard: pdf, jpg, jpeg, png, webp
	form.MaxSize(5<<20),                 // Standard 5 MB, upper limit 25 MB
	form.MaxFiles(3),                    // Standard 1, max. 20
	form.ToAsset("/Formulare/{form}/{year}"))
```

A form with file field is automatically sent as `multipart/form-data`.

The server checks the number, size, extension and content of each file.
It checks the PDF signature, requires valid UTF-8 without NUL for text files
and reads image headers before accepting images up to 50 megapixels.

Supported extensions include pdf, jpg/jpeg, png, gif, webp, txt, csv, docx,
xlsx, pptx, odt, ods and zip. Enable only the types your form needs.

ZIP-based attachments must have a readable directory with 1 to 10,000
entries and a declared total uncompressed size of at most 512 MiB.
Entries must use relative paths with forward slashes. Links and special
files are rejected. Office files must contain their expected main parts.
OpenDocument files must also declare the matching media type. Office
attachments with a VBA project named `vbaProject.bin` are rejected.

These checks inspect metadata without extracting files to disk. They do
not verify all entry contents or scan for malware. The stricter
[asset upload rules](assets.md#upload) still apply to `ToAsset`. Use a
different field for ZIP or ZIP-based Office attachments intended for email.

SVG and HTML are excluded. File names are cleaned up automatically.
For example, `Lebenslauf Müller.pdf` becomes `Lebenslauf-Mueller.pdf`.

Use:

- `ToAsset(ordner)` saves the file as a **private** asset. Missing folders are created, with the same name a suffix (`-2`) is attached. Assets without public reference remain private.
- `Mail.Attach` sends the file as an attachment, which also works without an asset.
- Without both, the file remains available only for hooks (`s.Files("anhang")`).

The total size of a request is limited to `TONKAGO_FORM_UPLOAD_MAX_MB` (standard 20).

### Assets and objects directly in the controller

Also without form definition are available in the Submit-Action (`site.FormContext`):

- `c.Assets.Upload(c, site.AssetUpload{Folder, Filename, Data})`: Upload as a system. Extension and content checked as above. Asset is private.
- `c.Objects`: `Create`, `Update`, `Publish`, `EnsureFolder`, `UniqueKey` and more, with class validation.

In the GET action (`site.Context`), `c.Objects` is only reading.

Entries from requests must be self-validated, most simply via a `form.Definition`.

## Security against bots

| Protection | Standard | Turn off/Change |
|---|---|---|
| CSRF token (signed, bound to the cookie) | always | – |
| Rate limit per client IP | always | – |
| Repeated submission (reload, back button, second click) | always | – |
| Honeypot (invisible field, name per form by HMAC) | Amount | `NoHoneypot()` |
| Time trap (time stamp from the signed token) | 3 s | `MinDuration(d)` |
| JS-Token (sets `forms.js` when sending) | Excl. | `RequireJS()` (Visitors without JS cannot send) |
| Link boundary in texts | 3 | `MaxLinks(n)`, `-1` = from |
| Word lock | – | `Block("casino", …)` |
| Captcha | Excl. | `Captcha()` |

Response to a hit:

- Honeypot: apparent success, nothing is processed, the hit is logged.
- Time Trap, JS, Captcha, Links and Word Lock: a message to the form error box.
- If a captcha is requested but not configured, it is not sent (fail closed) and an error is logged.

The same content from the same loaded form is processed once. A repeated
submission waits for the first one and then shows "This form has already been
sent." without a second object or email. After an error during processing the
repeated submission is refused with status 409, because an email may already be
on its way. The visitor opens the page again to send a new form. A form with
validation errors was not processed and can be sent again, and changed content
always counts as a new submission.

### Captcha

The server verifies each token with the provider (timeout 5 s). It checks
success and hostname, for reCAPTCHA v3 and Turnstile also the action and for
reCAPTCHA v3 the score. The action is the form name with `_` instead of `-`,
cut to 32 characters.

For local tests use the public test keys of
[Turnstile](https://developers.cloudflare.com/turnstile/troubleshooting/testing/),
[hCaptcha](https://docs.hcaptcha.com/#integration-testing-test-keys) or
[reCAPTCHA v2](https://developers.google.com/recaptcha/docs/faq). They accept
every visitor, so the application logs a warning at start and skips the
hostname check. reCAPTCHA v3 has no test keys; create one for `localhost`.

| Variables | Values |
|---|---|
| `TONKAGO_CAPTCHA_PROVIDER` | `recaptcha-v3`, `recaptcha-v2`, `turnstile`, `hcaptcha` |
| `TONKAGO_CAPTCHA_SITE_KEY` | public key |
| `TONKAGO_CAPTCHA_SECRET` | secret key |
| `TONKAGO_CAPTCHA_MIN_SCORE` | only v3, standard `0.5` |

Without these variables an administrator can set the CAPTCHA in Studio, for example on the settings page of the [form builder](https://github.com/TonkaGo/TonkaGoForms). The variables always win. Core stores the secret key encrypted with a key derived from `TONKAGO_SESSION_SECRET` and never shows it again. After a change of the session secret, enter the secret key once more. Until then forms with a CAPTCHA refuse submissions. Other instances follow a change within 10 seconds.

`End` adds the widget or script of the provider automatically. Note: The content security policy must allow the provider's domain, if one is set.

## Multilingualism

Each text (label, placeholder, help, messages, flash, submit label, `Pattern` message) is looked up for the language of the document; if there is the key, the translation applies; otherwise the text will be output unchanged, so both `form.Label("form.contact.name")` and `form.Label("Name")` work.

`TranslationDomain("shop")` looks up all texts of a form in that [translation domain](translations.md) first and then in `messages`. A text that equals its key counts as not translated.

Error messages, order:

1. `Message(code, …)` in the field;
2. `Messages(map)` at the definition;
3. translation key `form.<code>` (e.g. `form.required`);
4. built-in texts (de, en, fr, it, es).

`{n}` stands for the limit (length, number, size). For an application message
with several values, use the shared `github.com/TonkaGo/TonkaGoCore/i18n` formatter
after the form locale lookup, for example
`i18n.Format(c.Locale().T("Hello {name}, order {number} is ready."), site.Vars{"name": name, "number": number})`.
Only pass display values. Keep the source key constant.

Codes: `required`, `email`, `url`, `tel`, `number`, `date`, `min_len`, `max_len`, `min`, `max`, `pattern`, `choice`, `invalid`, `spam`, `too_fast`, `captcha`, `captcha_unavailable`, `js`, `file_type`, `file_size`, `file_count`, `file_invalid`, `file_again`, and the UI texts `submit`, `choose`, `yes`, `no`, `invalid_summary`, `failed` (processing error in the case of `OnError`) and `flow_expired`.

## Design

`End` integrates `/_tonkago/forms.css` once per page. The CSS is neutral and adjustable via variables such as `--tf-border`, `--tf-error`, `--tf-radius`, `--tf-gap`. On a dark page set `--tf-background` (fields, white by default) and `--tf-color`, because the text color comes from the page: `.theme .tonkago-form { --tf-background: #111; --tf-color: #fff; }`.

`Unstyled()` omits the stylesheet. `FormClass("…")` sets a class to `<form>`, `Class("…")` sets a class to the field wrapper.

Field IDs follow the scheme `tf-<form>-<field>`. Errors are connected via `aria-invalid` and `aria-describedby`. The error box has `role=alert`.

### Fields side by side

`Width` places fields in a grid of 12 columns. Fields share a row as long as their widths add up to 12 at most.

```go
form.New("address").
    Text("street", form.Label("Street")).
    Text("zip", form.Label("Postcode"), form.Width(4)).
    Text("city", form.Label("City"), form.Width(8)).
    StackBelow(form.StackSmall)
```

Below a certain size every field gets its own row. The size is measured on the form with a container query, not on the window. A form in a narrow column or in a brick therefore stacks on a large screen too.

| `StackBelow` | Fields share a row from |
|---|---|
| `form.StackSmall` | 22rem |
| `form.StackMedium` | 30rem, the default |
| `form.StackLarge` | 38rem |

Forms without `Width` keep their markup. The form is at most 40rem wide, change that with `max-width` on `.tonkago-form`. In your own markup with `Parts`, print `.Class` on the wrapper directly inside the form. With `Unstyled()` the classes `tonkago-form--grid`, `tonkago-form--from-<size>` and `tonkago-form-col-<n>` remain for your own CSS.

## Preview in the Studio

In the preview and in the editor, the form is shown deactivated.

## Boundaries

- POST is only possible on pages whose controller has a Submit Action. On unknown hosts (domain not associated with any site), the Core POST accepts only for `/`, so use a domain of the site for local tests, e.g. over `/etc/hosts`.
- The template of the page determines the document. An action controller provides only the default `site/documents/<action>.html` for new pages.
- The optional TonkaGoForms bundle builds an ordered field list in Studio. The project supplies its own processing rules. The following Core definitions work independently of that bundle.

## Own field types

A project or bundle can add an input that the Core does not have. A
`form.FieldType` is a plain Go value. It needs no change in Core or Studio.

```go
var starsTemplate = template.Must(template.New("stars").Parse(
	`{{range .Stars}}<label><input type="radio" id="{{$.ID}}-{{.}}" value="{{.}}" {{$.Attributes}}{{if eq . $.Value}} checked{{end}}> {{.}}</label>{{end}}`))

var Stars = form.FieldType{
	Name:  "stars",
	Label: "Stars",
	Group: true, // several inputs: fieldset with legend
	Render: func(in form.FieldInput) template.HTML {
		var b strings.Builder
		if err := starsTemplate.Execute(&b, struct {
			form.FieldInput
			Stars []string
		}{in, []string{"1", "2", "3", "4", "5"}}); err != nil {
			return ""
		}
		return template.HTML(b.String())
	},
	Validate: func(value string, _ *form.Field, _ form.Locale) (any, string) {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 5 {
			return nil, "Choose 1 to 5 stars."
		}
		return float64(n), ""
	},
}

form.New("review").Custom("score", Stars, form.Label("Your rating"), form.Required())
```

| Part | Purpose |
|---|---|
| `Name` | Kind of the field, also the class `tonkago-form-field--stars`. Names of built-in kinds are refused. |
| `Label`, `Choices` | Information for form builders. With `Choices` the field needs `form.Options(form.Choices(…))` and accepts only these values. |
| `Group` | Fieldset for a set of radio inputs. Without it a label points to `in.ID`. |
| `Render` | Prints the input only. Label, help and error come from the form. Print `in.Attributes` in every input. |
| `Validate` | Optional. Returns the stored value (`string`, `float64` or `bool`) or a message, which can be a translation key. |
| `Display` | Optional text for mails. |

The form applies required, length, choices, number range, pattern, own checks
and the spam check to such a field. Each field sends one value. `Render`
returns trusted HTML, so use `html/template` or escape every value yourself.
The field works with `.Form.Field`, `.Form.Parts` and in bricks. Styles and
scripts belong to the theme.

## Time and date-time inputs

```go
func booking() *form.Definition {
    return form.New("booking").
        DateTimeLocal("departure", form.Label("Preferred departure"), form.Required()).
        Time("return_time", form.Label("Return time")).
        SubmitLabel("Request a booking")
}
```

Use the same factory for GET and POST. Both inputs use minute precision.
The server rejects invalid dates, times, seconds and offsets. A local time
has no time zone. Resolve it using the site's intended location before
scheduling an event and handle ambiguous daylight saving times explicitly.

## Additional Go helpers

| Helper | Use |
|---|---|
| `SubmitLabel(text)` | Set the submit button caption. |
| `BeforeHooks()`, `AfterHooks()` | Inspect registered hooks. Use `Before` and `After` to register them. |
| `FlowSettings()`, `ErrorRedirect()` | Inspect the flow and the redirect used after processing failure. |
| `HasFiles()`, `MaxUploadBytes()` | Inspect upload requirements before reading files. |
| `form.HumanSize(bytes)`, `form.SafeFilename(name, extension)` | Format sizes and normalise filenames. Keep file type validation enabled. |
| `RenderStart`, `RenderField`, `RenderParts`, `RenderSubmit`, `RenderEnd` | Render with a shared `form.RenderState`. For the field helpers pass the name first. Check for nil from `RenderParts` on unknown names. |
| `form.CaptchaAction(name)` | Derive the provider action used for a named form. |
| `Translate(code, locale)` | Look up a message for a form and locale. |
| `form.NewSubmission(name, locale, values)` | Construct a submission from validated values. Public handlers should use `c.Handle` for validation and processing. |
