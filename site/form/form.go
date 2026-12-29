// Package form builds site forms in Go: fields with server-side
// validation (mirrored as browser pre-validation), rendering helpers,
// object binding, e-mails with placeholders and bot protection
// (honeypot, time trap, optional JavaScript check and captcha).
//
// A definition is declared once, usually as a package variable, and
// used by a page action (render) and its submit action (process):
//
//	var contactForm = form.New("contact").
//		Text("name", form.Label("Name"), form.Required()).
//		Email("email", form.Label("E-Mail"), form.Required()).
//		Textarea("message", form.Label("Nachricht"), form.Required(), form.MaxLen(4000)).
//		SaveObject("contact_request", "/Anfragen/{year}").
//		Mail(form.Mail{Document: "/emails/anfrage", To: []string{"office@example.com"}, ReplyToField: "email"}).
//		Flash("Danke für Ihre Nachricht!")
//
//	func (Contact) Contact(c *site.Context) error             { return c.Form(contactForm) }
//	func (Contact) ContactSubmit(c *site.FormContext) error   { return c.Handle(contactForm) }
//
// In the template: {{ .Form.Render }} (or Start/Field/Submit/End).
// See docs/forms.md in the core repository.
package form

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Kind is the input type of a field.
type Kind string

const (
	KindText          Kind = "text"
	KindEmail         Kind = "email"
	KindTel           Kind = "tel"
	KindURL           Kind = "url"
	KindNumber        Kind = "number"
	KindDate          Kind = "date"
	KindTime          Kind = "time"
	KindDateTimeLocal Kind = "datetime-local"
	KindTextarea      Kind = "textarea"
	KindSelect        Kind = "select"
	KindRadio         Kind = "radio"
	KindCheckbox      Kind = "checkbox"
	KindCheckboxes    Kind = "checkboxes"
	KindHidden        Kind = "hidden"
	KindFile          Kind = "file"
)

// FormError is the error key of messages that concern the whole form
// (time trap, captcha, spam) rather than one field.
const FormError = "_form"

// Reserved request fields the host adds to every form.
const (
	FieldToken = "_csrf"
	FieldForm  = "_form"
	FieldJS    = "_js"
	FieldBrick = "_brick"
)

var (
	namePattern      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
	fieldNamePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,63}$`)
)

// Choice is one option of a select, radio or checkboxes field.
type Choice struct {
	Value string
	Label string
}

// Choices builds choices from value/label pairs:
// form.Choices("de", "Deutsch", "en", "English").
func Choices(pairs ...string) []Choice {
	if len(pairs)%2 != 0 {
		panic("form.Choices: value/label pairs expected")
	}
	choices := make([]Choice, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		choices = append(choices, Choice{Value: pairs[i], Label: pairs[i+1]})
	}
	return choices
}

// Field is one input of a form.
type Field struct {
	Name        string
	Kind        Kind
	Label       string
	Placeholder string
	Help        string
	Required    bool
	MinLen      int
	MaxLen      int
	Min         *float64
	Max         *float64
	Pattern     *regexp.Regexp
	PatternText string
	// SameAs names the field this one must equal (password or e-mail
	// confirmation); MinDate and MaxDate bound date fields
	// (YYYY-MM-DD or "today").
	SameAs       string
	MinDate      string
	MaxDate      string
	Choices      []Choice
	Default      any
	MapTo        string
	Autocomplete string
	Class        string
	// Columns is the width in the 12-column grid of the form, 0 is the
	// whole row (see Width).
	Columns int
	// File fields (see File, Accept, MaxSize, MaxFiles, ToAsset).
	Accept      []string
	MaxSize     int64
	MaxFiles    int
	AssetFolder string
	checks      []func(value any) string
	messages    map[string]string
	custom      *FieldType
}

// FieldOption configures a field.
type FieldOption func(*Field)

// Texts (labels, placeholders, help, choices, messages, flash) may be
// translation keys: the host looks them up in the site translations
// (domain "messages") for the page language and falls back to the
// text itself.

// Label is the visible label (text or translation key).
func Label(text string) FieldOption { return func(f *Field) { f.Label = text } }

// Placeholder is the input placeholder.
func Placeholder(text string) FieldOption { return func(f *Field) { f.Placeholder = text } }

// Help is a hint shown below the input.
func Help(text string) FieldOption { return func(f *Field) { f.Help = text } }

// Required makes the field mandatory (a checkbox must be ticked).
func Required() FieldOption { return func(f *Field) { f.Required = true } }

// MinLen is the minimum number of characters.
func MinLen(n int) FieldOption { return func(f *Field) { f.MinLen = n } }

// MaxLen is the maximum number of characters.
func MaxLen(n int) FieldOption { return func(f *Field) { f.MaxLen = n } }

// Min is the smallest allowed number.
func Min(n float64) FieldOption { return func(f *Field) { f.Min = &n } }

// Max is the largest allowed number.
func Max(n float64) FieldOption { return func(f *Field) { f.Max = &n } }

// Pattern requires the value to match a regular expression (RE2
// syntax; also checked in the browser when JavaScript understands it).
// message is shown when it does not match.
func Pattern(expression, message string) FieldOption {
	compiled := regexp.MustCompile(`^(?:` + expression + `)$`)
	return func(f *Field) {
		f.Pattern = compiled
		f.PatternText = message
	}
}

// SameAs requires this field to equal another field of the form (the
// confirmation of a password or e-mail address). The error shows on this
// field (code same_as).
func SameAs(other string) FieldOption { return func(f *Field) { f.SameAs = other } }

// MinDate and MaxDate bound a date field: "2026-01-31" or "today"
// (checked on the server, and by the browser's date picker).
func MinDate(date string) FieldOption { return func(f *Field) { f.MinDate = date } }
func MaxDate(date string) FieldOption { return func(f *Field) { f.MaxDate = date } }

// Default is the initial value (string, bool, float64 or []string).
func Default(value any) FieldOption { return func(f *Field) { f.Default = value } }

// MapTo stores the field under another object field name; "-" keeps
// it out of the object (e.g. a consent checkbox).
func MapTo(objectField string) FieldOption { return func(f *Field) { f.MapTo = objectField } }

// Autocomplete sets the autocomplete attribute (e.g. "given-name").
func Autocomplete(value string) FieldOption { return func(f *Field) { f.Autocomplete = value } }

// Class adds CSS classes to the field wrapper.
func Class(value string) FieldOption { return func(f *Field) { f.Class = value } }

// Width places the field in a grid of 12 columns: 6 is half a row, 4 a third,
// 3 a quarter. Fields share a row as soon as the form has enough room, see
// StackBelow. Without Width a field fills the row.
func Width(columns int) FieldOption { return func(f *Field) { f.Columns = columns } }

// Stack is the room a form needs before fields share a row. It is measured on
// the form and not on the window, so it also fits a narrow column or a brick.
type Stack string

const (
	StackSmall  Stack = "small"  // 22rem
	StackMedium Stack = "medium" // 30rem, the default
	StackLarge  Stack = "large"  // 38rem
)

// StackBelow sets below which size every field gets its own row.
func (d *Definition) StackBelow(size Stack) *Definition { d.stack = size; return d }

// Check adds a custom server-side validation; it returns an error
// message or "".
func Check(check func(value any) string) FieldOption {
	return func(f *Field) { f.checks = append(f.checks, check) }
}

// Message overrides one built-in message of this field (codes:
// required, email, url, tel, number, date, min_len, max_len, min, max,
// pattern, choice).
func Message(code, text string) FieldOption {
	return func(f *Field) {
		if f.messages == nil {
			f.messages = map[string]string{}
		}
		f.messages[code] = text
	}
}

// ObjectTarget describes where a submission is stored.
type ObjectTarget struct {
	ClassKey string
	Folder   string
	Publish  bool
	KeyFrom  []string
}

// ObjectOption configures SaveObject.
type ObjectOption func(*ObjectTarget)

// Publish stores the object published (default: unpublished draft).
func Publish() ObjectOption { return func(t *ObjectTarget) { t.Publish = true } }

// KeyFrom builds the object key from these field values (default:
// form name and timestamp); the host keeps it unique.
func KeyFrom(fields ...string) ObjectOption {
	return func(t *ObjectTarget) { t.KeyFrom = append(t.KeyFrom, fields...) }
}

// Mail is one e-mail sent after a valid submission. The e-mail
// document is maintained in the studio; the submitted values fill its
// placeholders ({{ name }} in subject and text, .Data.name in its
// template) plus {{ all_fields }} (table of all fields), {{ form }},
// {{ date }}, {{ page }}, {{ object_id }} and {{ object_path }}.
type Mail struct {
	// Document is the path of the e-mail document ("/emails/anfrage");
	// DocumentID may be used instead.
	Document   string
	DocumentID int64
	// To are fixed recipients; ToField adds the address entered in an
	// email field (confirmation to the visitor). Without both the mail
	// goes to the "to" address of the e-mail document.
	To      []string
	ToField string
	// Cc and Bcc replace the copies of the e-mail document.
	Cc  []string
	Bcc []string
	// ReplyToField answers go to the address entered in this email
	// field (typical for notifications to the office).
	ReplyToField string
	// Data adds fixed placeholder values.
	Data map[string]any
	// If sends the mail only when it returns true (e.g. a "copy to me"
	// checkbox).
	If func(*Submission) bool
	// Attach sends the uploads of these file fields as attachments.
	Attach []string
	// Optional mails do not stop the submission: a failure is only logged.
	// Use it when the submission is stored anyway.
	Optional bool
}

// Hook runs during processing: Before after validation (it may Fail
// fields or change values), After when object and mails are done.
type Hook func(ctx context.Context, s *Submission) error

// Security configures the bot protection of one form.
type Security struct {
	// Honeypot adds an invisible field bots fill in (default on).
	Honeypot bool
	// MinDuration rejects submissions sent faster than a human can
	// (default 3s, measured from the signed form token).
	MinDuration time.Duration
	// RequireJS requires a value set by the form script (off by
	// default; visitors without JavaScript cannot submit).
	RequireJS bool
	// Captcha requires the configured captcha provider.
	Captcha bool
	// MaxLinks rejects texts with more links (default 3, -1 = off).
	MaxLinks int
	// Blocklist rejects texts containing one of these words.
	Blocklist []string
}

// Definition is a form: fields, processing steps and protection.
type Definition struct {
	name        string
	fields      []*Field
	byName      map[string]*Field
	object      *ObjectTarget
	mails       []Mail
	flash       string
	redirect    string
	submitLabel string
	unstyled    bool
	security    Security
	before      []Hook
	after       []Hook
	messages    map[string]string
	class       string
	stack       Stack
	// flow links this form to other steps (Flow); errorRedirect is
	// the OnError page.
	flow          *FlowConfig
	errorRedirect string
	// domain is the translation domain of the texts, "" for the site.
	domain string
}

// New starts a form definition. The name ([a-z][a-z0-9_-]*) identifies
// the form on the page and is the captcha action.
func New(name string) *Definition {
	if !namePattern.MatchString(name) {
		panic(fmt.Sprintf("form.New: invalid form name %q", name))
	}
	return &Definition{
		name:     name,
		byName:   map[string]*Field{},
		security: Security{Honeypot: true, MinDuration: 3 * time.Second, MaxLinks: 3},
	}
}

func (d *Definition) add(name string, kind Kind, choices []Choice, options []FieldOption) *Definition {
	if !fieldNamePattern.MatchString(name) || strings.HasPrefix(name, "_") {
		panic(fmt.Sprintf("form %s: invalid field name %q", d.name, name))
	}
	if _, exists := d.byName[name]; exists {
		panic(fmt.Sprintf("form %s: duplicate field %q", d.name, name))
	}
	field := &Field{Name: name, Kind: kind, Choices: choices}
	for _, option := range options {
		option(field)
	}
	switch kind {
	case KindSelect, KindRadio, KindCheckboxes:
		if len(choices) == 0 {
			panic(fmt.Sprintf("form %s: field %q needs choices", d.name, name))
		}
	}
	d.fields = append(d.fields, field)
	d.byName[name] = field
	return d
}

// Text adds a single-line text input.
func (d *Definition) Text(name string, options ...FieldOption) *Definition {
	return d.add(name, KindText, nil, options)
}

// Email adds an e-mail input (validated address, usable as recipient).
func (d *Definition) Email(name string, options ...FieldOption) *Definition {
	return d.add(name, KindEmail, nil, options)
}

// Tel adds a phone number input.
func (d *Definition) Tel(name string, options ...FieldOption) *Definition {
	return d.add(name, KindTel, nil, options)
}

// URL adds a web address input (http/https only).
func (d *Definition) URL(name string, options ...FieldOption) *Definition {
	return d.add(name, KindURL, nil, options)
}

// Number adds a number input (stored as float64).
func (d *Definition) Number(name string, options ...FieldOption) *Definition {
	return d.add(name, KindNumber, nil, options)
}

// Time accepts a local clock time with minute precision.
func (d *Definition) Time(name string, options ...FieldOption) *Definition {
	return d.add(name, KindTime, nil, options)
}

// DateTimeLocal accepts a local date and time. It does not infer a time zone.
func (d *Definition) DateTimeLocal(name string, options ...FieldOption) *Definition {
	return d.add(name, KindDateTimeLocal, nil, options)
}

// Date adds a date input (stored as YYYY-MM-DD).
func (d *Definition) Date(name string, options ...FieldOption) *Definition {
	return d.add(name, KindDate, nil, options)
}

// Textarea adds a multi-line text input.
func (d *Definition) Textarea(name string, options ...FieldOption) *Definition {
	return d.add(name, KindTextarea, nil, options)
}

// Select adds a drop-down with fixed choices.
func (d *Definition) Select(name string, choices []Choice, options ...FieldOption) *Definition {
	return d.add(name, KindSelect, choices, options)
}

// Radio adds a radio group with fixed choices.
func (d *Definition) Radio(name string, choices []Choice, options ...FieldOption) *Definition {
	return d.add(name, KindRadio, choices, options)
}

// Checkbox adds a single checkbox (stored as bool).
func (d *Definition) Checkbox(name string, options ...FieldOption) *Definition {
	return d.add(name, KindCheckbox, nil, options)
}

// Checkboxes adds a multiple choice (stored as []string).
func (d *Definition) Checkboxes(name string, choices []Choice, options ...FieldOption) *Definition {
	return d.add(name, KindCheckboxes, choices, options)
}

// Hidden adds a hidden field. Its value comes from the visitor's
// browser: never trust it for prices, ids or permissions.
func (d *Definition) Hidden(name string, options ...FieldOption) *Definition {
	return d.add(name, KindHidden, nil, options)
}

// SaveObject stores each valid submission as an object of the class
// in the folder (placeholders {year}, {month}, {day}, {form}; created
// when missing). Fields map by name (or MapTo) to class fields.
func (d *Definition) SaveObject(classKey, folder string, options ...ObjectOption) *Definition {
	target := &ObjectTarget{ClassKey: classKey, Folder: folder}
	for _, option := range options {
		option(target)
	}
	d.object = target
	return d
}

// Mail sends an e-mail document after a valid submission (several
// calls send several mails, e.g. office notification + confirmation).
func (d *Definition) Mail(mail Mail) *Definition {
	d.mails = append(d.mails, mail)
	return d
}

// TranslationDomain looks up all texts of the form in this translation
// domain first and then among the translations of the site.
func (d *Definition) TranslationDomain(domain string) *Definition { d.domain = domain; return d }

// Flash is the success message shown after the redirect.
func (d *Definition) Flash(message string) *Definition { d.flash = message; return d }

// Redirect sends the visitor to a local path after success (default:
// the form page).
func (d *Definition) Redirect(path string) *Definition { d.redirect = path; return d }

// SubmitLabel is the text of the submit button.
func (d *Definition) SubmitLabel(label string) *Definition { d.submitLabel = label; return d }

// FormClass adds CSS classes to the form element.
func (d *Definition) FormClass(class string) *Definition { d.class = class; return d }

// Unstyled skips the default form stylesheet.
func (d *Definition) Unstyled() *Definition { d.unstyled = true; return d }

// Captcha requires the captcha configured for the installation
// (TONKAGO_CAPTCHA_PROVIDER: recaptcha-v3, recaptcha-v2, turnstile,
// hcaptcha). Without configuration the form refuses submissions.
func (d *Definition) Captcha() *Definition { d.security.Captcha = true; return d }

// RequireJS requires the form script to run in the browser.
func (d *Definition) RequireJS() *Definition { d.security.RequireJS = true; return d }

// NoHoneypot removes the invisible bot field.
func (d *Definition) NoHoneypot() *Definition { d.security.Honeypot = false; return d }

// MinDuration sets the time trap (0 disables it).
func (d *Definition) MinDuration(duration time.Duration) *Definition {
	d.security.MinDuration = duration
	return d
}

// MaxLinks limits links in text fields (-1 disables the check).
func (d *Definition) MaxLinks(n int) *Definition { d.security.MaxLinks = n; return d }

// Block rejects submissions whose texts contain one of the words.
func (d *Definition) Block(words ...string) *Definition {
	for _, word := range words {
		if word = strings.TrimSpace(strings.ToLower(word)); word != "" {
			d.security.Blocklist = append(d.security.Blocklist, word)
		}
	}
	return d
}

// Before adds a hook that runs after validation, before storing.
func (d *Definition) Before(hook Hook) *Definition { d.before = append(d.before, hook); return d }

// After adds a hook that runs after object and mails.
func (d *Definition) After(hook Hook) *Definition { d.after = append(d.after, hook); return d }

// Messages overrides built-in messages for all fields (see Message).
func (d *Definition) Messages(messages map[string]string) *Definition {
	if d.messages == nil {
		d.messages = map[string]string{}
	}
	for code, text := range messages {
		d.messages[code] = text
	}
	return d
}

// Name is the form name.
func (d *Definition) Name() string { return d.name }

// Fields lists the fields in order.
func (d *Definition) Fields() []*Field { return d.fields }

// Field returns one field.
func (d *Definition) Field(name string) (*Field, bool) {
	field, ok := d.byName[name]
	return field, ok
}

// Object is the storage target (nil without SaveObject).
func (d *Definition) Object() *ObjectTarget { return d.object }

// Mails lists the configured e-mails.
func (d *Definition) Mails() []Mail { return d.mails }

// Security is the bot protection configuration.
func (d *Definition) Security() Security { return d.security }

// Success returns flash message and redirect target.
func (d *Definition) Success() (flash, redirect string) { return d.flash, d.redirect }

// BeforeHooks and AfterHooks return the hooks (host side).
func (d *Definition) BeforeHooks() []Hook { return d.before }
func (d *Definition) AfterHooks() []Hook  { return d.after }

// Check reports configuration errors that only show once all parts
// are declared (mail fields, redirect).
func (d *Definition) Check() error {
	for _, field := range d.fields {
		if field.Columns < 0 || field.Columns > gridColumns {
			return fmt.Errorf("form %s: Width of field %q must be 1 to %d", d.name, field.Name, gridColumns)
		}
	}
	switch d.stack {
	case "", StackSmall, StackMedium, StackLarge:
	default:
		return fmt.Errorf("form %s: unknown StackBelow size %q", d.name, d.stack)
	}
	for i, mail := range d.mails {
		if mail.Document == "" && mail.DocumentID < 1 {
			return fmt.Errorf("form %s: mail %d needs Document or DocumentID", d.name, i+1)
		}
		if mail.Document != "" && !strings.HasPrefix(mail.Document, "/") {
			return fmt.Errorf("form %s: mail document path %q must start with /", d.name, mail.Document)
		}
		for _, name := range mail.Attach {
			if field, ok := d.byName[name]; !ok || field.Kind != KindFile {
				return fmt.Errorf("form %s: mail attachment %q must be a File field", d.name, name)
			}
		}
		for _, name := range []string{mail.ToField, mail.ReplyToField} {
			if name == "" {
				continue
			}
			if field, ok := d.byName[name]; !ok || field.Kind != KindEmail {
				return fmt.Errorf("form %s: mail field %q must be an Email field", d.name, name)
			}
		}
	}
	if d.redirect != "" && !localPath(d.redirect) {
		return fmt.Errorf("form %s: redirect must be a local path", d.name)
	}
	if err := d.checkFlow(); err != nil {
		return err
	}
	if d.object != nil && (d.object.ClassKey == "" || !strings.HasPrefix(d.object.Folder, "/")) {
		return fmt.Errorf("form %s: SaveObject needs a class and a folder path starting with /", d.name)
	}
	if d.object != nil {
		for _, name := range d.object.KeyFrom {
			if _, ok := d.byName[name]; !ok {
				return fmt.Errorf("form %s: KeyFrom field %q does not exist", d.name, name)
			}
		}
	}
	return nil
}

// localPath accepts "/path" (no scheme, no host, no backslash or line
// break); the host validates redirects once more before sending them.
func localPath(path string) bool {
	return strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.ContainsAny(path, "\\\r\n")
}

// Verdict is the outcome of the host's bot checks.
type Verdict struct {
	// Bot: answer like a success but process nothing.
	Bot bool
	// Error: message code for the whole form (too_fast, captcha,
	// captcha_unavailable, js).
	Error string
	// Reason is logged.
	Reason string
}
