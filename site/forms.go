package site

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/tonkago/tonkago/site/form"
)

// FormGuard runs the host's bot checks for one submission: honeypot,
// time trap (signed form token), JavaScript check and captcha.
type FormGuard interface {
	Check(ctx context.Context, definition *form.Definition, values url.Values) form.Verdict
}

// FormUse is one form a page action shows (Context.Form).
type FormUse struct {
	Definition *form.Definition
	Prefill    map[string]any
}

// AddForm registers a form for the page (host renders it as .Form).
func (r *Response) AddForm(use FormUse) {
	if r == nil || use.Definition == nil {
		return
	}
	for i, existing := range r.forms {
		if existing.Definition.Name() == use.Definition.Name() {
			r.forms[i] = use
			return
		}
	}
	r.forms = append(r.forms, use)
}

// Forms returns the forms registered by the page action.
func (r *Response) Forms() []FormUse {
	if r == nil {
		return nil
	}
	return r.forms
}

type formOptions struct {
	values   map[string]any
	objectID int64
}

// FormOption configures Context.Form and FormContext.Handle.
type FormOption func(*formOptions)

// WithValues prefills fields (field name → value).
func WithValues(values map[string]any) FormOption {
	return func(o *formOptions) {
		if o.values == nil {
			o.values = map[string]any{}
		}
		for key, value := range values {
			o.values[key] = value
		}
	}
}

// WithObject binds a published object: Form prefills the fields from
// it, Handle updates it instead of creating a new one. The id must
// come from a trusted source (the logged-in member, a signed link),
// never from a form field.
func WithObject(id int64) FormOption {
	return func(o *formOptions) { o.objectID = id }
}

func collectFormOptions(options []FormOption) formOptions {
	collected := formOptions{}
	for _, option := range options {
		if option != nil {
			option(&collected)
		}
	}
	return collected
}

// objectField is the object field a form field maps to ("" = skip).
func objectField(field *form.Field) string {
	switch {
	case field.MapTo == "-":
		return ""
	case field.MapTo != "":
		return field.MapTo
	}
	return field.Name
}

// Form shows a form on the page: {{ .Form.Render }} in the template
// (or Start/Field/Submit/End). Several forms per page are possible
// ({{ (.Form.Get "name").Render }}).
func (c *Context) Form(definition *form.Definition, options ...FormOption) error {
	if definition == nil {
		return errors.New("site: Form needs a definition")
	}
	if err := definition.Check(); err != nil {
		return err
	}
	collected := collectFormOptions(options)
	prefill := map[string]any{}
	if collected.objectID > 0 {
		if c.Objects == nil {
			return errors.New("site: object reader unavailable for form binding")
		}
		object, err := c.Objects.ByID(c, collected.objectID)
		if err != nil {
			return fmt.Errorf("form %s: load bound object: %w", definition.Name(), err)
		}
		if object == nil {
			return fmt.Errorf("form %s: bound object %d not found or not published", definition.Name(), collected.objectID)
		}
		for _, field := range definition.Fields() {
			if key := objectField(field); key != "" {
				if value, ok := object.Data[key]; ok {
					prefill[field.Name] = value
				}
			}
		}
	}
	for key, value := range collected.values {
		prefill[key] = value
	}
	c.Response.AddForm(FormUse{Definition: definition, Prefill: prefill})
	return nil
}

// Locale is the language and site translation lookup of the request.
func (c *FormContext) Locale() form.Locale {
	return form.Locale{Language: c.Language, Translate: c.Translate}
}

// Posted reports whether the submission belongs to the named form
// (pages with several forms).
func (c *FormContext) Posted(name string) bool {
	return c.Values.Get(form.FieldForm) == name
}

// Handle processes a submission of the form: bot checks, validation,
// Before hooks, object, e-mails, After hooks, success answer. Field
// errors redisplay the form with the entered values.
func (c *FormContext) Handle(definition *form.Definition, options ...FormOption) error {
	if definition == nil {
		return errors.New("site: Handle needs a definition")
	}
	if err := definition.Check(); err != nil {
		return err
	}
	collected := collectFormOptions(options)
	locale := c.Locale()
	flash, redirect := definition.Success()
	flash = locale.T(flash)
	if !c.Posted(definition.Name()) {
		c.Fail(form.FormError, definition.Translate("invalid", locale))
		return nil
	}
	if c.Guard == nil {
		return errors.New("site: form protection unavailable")
	}
	verdict := c.Guard.Check(c, definition, c.Values)
	if verdict.Bot {
		// Answer like a success so bots learn nothing; process nothing.
		slog.InfoContext(c, "form submission discarded as bot", "form", definition.Name(), "document", c.DocumentID, "reason", verdict.Reason)
		c.Flash(flash)
		c.RedirectTo(redirect)
		return nil
	}
	if verdict.Error != "" {
		slog.InfoContext(c, "form submission refused", "form", definition.Name(), "document", c.DocumentID, "reason", verdict.Reason)
		c.Fail(form.FormError, definition.Translate(verdict.Error, locale))
		return nil
	}
	result := definition.Validate(form.Input{Values: c.Values, Files: c.Files, Locale: locale})
	if !result.Valid() {
		for field, message := range result.Errors {
			c.Fail(field, message)
		}
		return nil
	}
	submission := form.NewSubmission(definition.Name(), locale, result.Values)
	submission.ObjectID = collected.objectID
	for _, hook := range definition.BeforeHooks() {
		if err := hook(c, submission); err != nil {
			return err
		}
		if errs := submission.Errors(); len(errs) > 0 {
			for field, message := range errs {
				c.Fail(field, message)
			}
			return nil
		}
	}
	if err := c.storeFormAssets(definition, submission); err != nil {
		return err
	}
	if !submission.SkipObject {
		if err := c.storeFormObject(definition, submission, collected.objectID); err != nil {
			return err
		}
	}
	if !submission.SkipMails {
		if err := c.sendFormMails(definition, submission); err != nil {
			return err
		}
	}
	for _, hook := range definition.AfterHooks() {
		if err := hook(c, submission); err != nil {
			return err
		}
	}
	if submission.Flash != "" {
		flash = locale.T(submission.Flash)
	}
	if submission.Redirect != "" {
		redirect = submission.Redirect
	}
	c.Flash(flash)
	c.RedirectTo(redirect)
	return nil
}

// formObjectData maps the values to object fields. Uploads stored as
// assets become asset ids (one file: id, several: id list); uploads
// without asset are not stored. The JSON round trip gives the object
// service its usual value shapes (numbers as json.Number).
func formObjectData(definition *form.Definition, values map[string]any) (map[string]any, error) {
	data := map[string]any{}
	for _, field := range definition.Fields() {
		key := objectField(field)
		if key == "" {
			continue
		}
		value, ok := values[field.Name]
		if !ok {
			continue
		}
		if files, isFiles := value.([]form.File); isFiles {
			ids := make([]int64, 0, len(files))
			for _, file := range files {
				if file.AssetID > 0 {
					ids = append(ids, file.AssetID)
				}
			}
			switch {
			case len(ids) == 0:
				continue
			case field.MaxFiles == 1:
				value = ids[0]
			default:
				value = ids
			}
		}
		data[key] = value
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("form %s: encode object data: %w", definition.Name(), err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	normalized := map[string]any{}
	if err := decoder.Decode(&normalized); err != nil {
		return nil, fmt.Errorf("form %s: decode object data: %w", definition.Name(), err)
	}
	return normalized, nil
}

// storeFormAssets stores the uploads of ToAsset fields.
func (c *FormContext) storeFormAssets(definition *form.Definition, submission *form.Submission) error {
	now := time.Now()
	for _, field := range definition.Fields() {
		if field.Kind != form.KindFile || field.AssetFolder == "" {
			continue
		}
		files := submission.Files(field.Name)
		if len(files) == 0 {
			continue
		}
		if c.Assets == nil {
			return errors.New("site: asset storage unavailable for form uploads")
		}
		folder := expandFormFolder(field.AssetFolder, definition.Name(), now)
		for i := range files {
			created, err := c.Assets.Upload(c, AssetUpload{Folder: folder, Filename: files[i].Filename, Data: files[i].Data})
			if err != nil {
				return fmt.Errorf("form %s: store upload: %w", definition.Name(), err)
			}
			files[i].AssetID, files[i].AssetPath = created.ID, created.Path
		}
		submission.Values[field.Name] = files
	}
	return nil
}

func (c *FormContext) storeFormObject(definition *form.Definition, submission *form.Submission, boundID int64) error {
	target := definition.Object()
	if target == nil && boundID == 0 {
		return nil
	}
	if c.Objects == nil {
		return errors.New("site: form object service unavailable")
	}
	data, err := formObjectData(definition, submission.Values)
	if err != nil {
		return err
	}
	if boundID > 0 {
		current, err := c.Objects.ByID(c, boundID)
		if err != nil {
			return fmt.Errorf("form %s: load bound object: %w", definition.Name(), err)
		}
		if current == nil {
			return fmt.Errorf("form %s: bound object %d not found or not published", definition.Name(), boundID)
		}
		merged := make(map[string]any, len(current.Data)+len(data))
		for key, value := range current.Data {
			merged[key] = value
		}
		for key, value := range data {
			merged[key] = value
		}
		if err := c.Objects.Update(c, boundID, merged); err != nil {
			return err
		}
		submission.ObjectID, submission.ObjectPath = current.ID, current.Path
		return nil
	}
	now := time.Now()
	folder := expandFormFolder(target.Folder, definition.Name(), now)
	parentID, err := c.Objects.EnsureFolder(c, folder)
	if err != nil {
		return err
	}
	base := formKeyBase(definition, submission, target.KeyFrom, now)
	key, err := c.Objects.UniqueKey(c, &parentID, base)
	if err != nil {
		return err
	}
	created, err := c.Objects.Create(c, NewObject{ParentID: &parentID, Key: key, ClassKey: target.ClassKey, Data: data, Published: target.Publish})
	if err != nil {
		return err
	}
	submission.ObjectID, submission.ObjectPath = created.ID, created.Path
	return nil
}

func expandFormFolder(folder, name string, now time.Time) string {
	replacer := strings.NewReplacer("{year}", now.Format("2006"), "{month}", now.Format("01"), "{day}", now.Format("02"), "{form}", name)
	return replacer.Replace(folder)
}

func formKeyBase(definition *form.Definition, submission *form.Submission, fields []string, now time.Time) string {
	parts := make([]string, 0, len(fields))
	for _, name := range fields {
		if value := slugPart(submission.String(name)); value != "" {
			parts = append(parts, value)
		}
	}
	if len(parts) == 0 {
		return definition.Name() + "-" + now.Format("20060102-150405")
	}
	base := strings.Join(parts, "-")
	if len(base) > 80 {
		base = strings.TrimRight(base[:80], "-")
	}
	return base
}

func slugPart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "é", "e", "è", "e", "à", "a", "ç", "c")
	value = replacer.Replace(value)
	var b strings.Builder
	dash := false
	for _, r := range value {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// formMailData are the placeholder values of one submission: each
// field as display text (choice labels, yes/no), all_fields as an
// escaped HTML table and the meta values.
func (c *FormContext) formMailData(definition *form.Definition, submission *form.Submission) map[string]any {
	locale := submission.Locale
	data := map[string]any{}
	var table strings.Builder
	table.WriteString(`<table class="tonkago-form-fields" cellpadding="6" cellspacing="0" border="0">`)
	for _, field := range definition.Fields() {
		if field.Kind == form.KindHidden {
			if value, ok := submission.Values[field.Name]; ok {
				data[field.Name] = fmt.Sprint(value)
			}
			continue
		}
		text := displayValue(definition, field, submission.Values[field.Name], locale)
		data[field.Name] = text
		label := locale.T(field.Label)
		if label == "" {
			label = field.Name
		}
		table.WriteString(`<tr><th align="left" valign="top">` + template.HTMLEscapeString(label) + `</th><td>` +
			strings.ReplaceAll(template.HTMLEscapeString(text), "\n", "<br>") + `</td></tr>`)
	}
	table.WriteString(`</table>`)
	data["all_fields"] = template.HTML(table.String())
	data["form"] = definition.Name()
	data["date"] = time.Now().Format("02.01.2006 15:04")
	page := c.Document.Title
	if page == "" {
		page = c.Path
	}
	data["page"] = page
	data["page_path"] = c.Path
	if submission.ObjectID > 0 {
		data["object_id"] = fmt.Sprint(submission.ObjectID)
		data["object_path"] = submission.ObjectPath
	}
	for key, value := range submission.MailData {
		data[key] = value
	}
	return data
}

func displayValue(definition *form.Definition, field *form.Field, value any, locale form.Locale) string {
	labelOf := func(raw string) string {
		for _, choice := range field.Choices {
			if choice.Value == raw {
				return locale.T(choice.Label)
			}
		}
		return raw
	}
	switch typed := value.(type) {
	case nil:
		if field.Kind == form.KindCheckbox {
			return definition.Translate("no", locale)
		}
		return ""
	case bool:
		if typed {
			return definition.Translate("yes", locale)
		}
		return definition.Translate("no", locale)
	case []form.File:
		names := make([]string, len(typed))
		for i, file := range typed {
			names[i] = file.Filename + " (" + form.HumanSize(file.Size) + ")"
		}
		return strings.Join(names, ", ")
	case []string:
		labels := make([]string, len(typed))
		for i, entry := range typed {
			labels[i] = labelOf(entry)
		}
		return strings.Join(labels, ", ")
	case string:
		if field.Kind == form.KindSelect || field.Kind == form.KindRadio {
			return labelOf(typed)
		}
		return typed
	}
	return fmt.Sprint(value)
}

func (c *FormContext) sendFormMails(definition *form.Definition, submission *form.Submission) error {
	mails := definition.Mails()
	if len(mails) == 0 {
		return nil
	}
	if c.Email == nil {
		return errors.New("site: e-mail sending unavailable")
	}
	base := c.formMailData(definition, submission)
	for _, mail := range mails {
		if mail.If != nil && !mail.If(submission) {
			continue
		}
		recipients := append([]string{}, mail.To...)
		if mail.ToField != "" {
			if address := submission.String(mail.ToField); address != "" {
				recipients = append(recipients, address)
			}
		}
		if len(recipients) == 0 {
			continue
		}
		var replyTo []string
		if mail.ReplyToField != "" {
			if address := submission.String(mail.ReplyToField); address != "" {
				replyTo = []string{address}
			}
		}
		var attachments []EmailAttachment
		for _, name := range mail.Attach {
			for _, file := range submission.Files(name) {
				attachments = append(attachments, EmailAttachment{Filename: file.Filename, ContentType: file.ContentType, Data: file.Data})
			}
		}
		data := make(map[string]any, len(base)+len(mail.Data))
		for key, value := range base {
			data[key] = value
		}
		for key, value := range mail.Data {
			data[key] = value
		}
		if _, err := c.Email.Send(c, EmailMessage{
			DocumentID: mail.DocumentID, DocumentPath: mail.Document,
			Recipients: recipients, Bcc: mail.Bcc, ReplyTo: replyTo, Data: data,
			Attachments: attachments,
		}); err != nil {
			return err
		}
	}
	return nil
}
