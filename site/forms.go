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

	"github.com/TonkaGo/TonkaGoCore/site/form"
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

// Form shows a form definition in the brick: its template prints it with
// {{ .Form.Render }} or the single parts, like a page form. The
// Submit of the brick controller passes the same definition to Handle.
func (c *BrickContext) Form(definition *form.Definition) error {
	if definition == nil {
		return errors.New("site: Form needs a definition")
	}
	if err := definition.Check(); err != nil {
		return err
	}
	c.Response.AddForm(FormUse{Definition: definition})
	return nil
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
// ({{ (.Form.Get "name").Render }}). A flow step prefills its fields
// from the flow object; without a running flow it redirects to the
// first step (RequireFlow).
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
		prefillFromObject(definition, object.Data, prefill)
	} else if flow := definition.FlowSettings(); flow != nil {
		if current, ok := c.Flows[flow.Name]; ok && current.ID > 0 {
			prefillFromObject(definition, current.Data, prefill)
		} else if flow.Start != "" && !c.Preview && strings.TrimSuffix(flow.Start, "/") != strings.TrimSuffix(c.Path, "/") {
			return c.Redirect(flow.Start)
		}
	}
	for key, value := range collected.values {
		prefill[key] = value
	}
	c.Response.AddForm(FormUse{Definition: definition, Prefill: prefill})
	return nil
}

// prefillFromObject copies the mapped object values into the prefill
// (plain values only: localized or structured data is skipped).
func prefillFromObject(definition *form.Definition, data map[string]any, prefill map[string]any) {
	for _, field := range definition.Fields() {
		if field.Kind == form.KindFile {
			continue
		}
		key := objectField(field)
		if key == "" {
			continue
		}
		switch value := data[key].(type) {
		case string, bool, float64, int, int64, json.Number:
			prefill[field.Name] = value
		case []any:
			list := make([]string, 0, len(value))
			for _, item := range value {
				if text, ok := item.(string); ok {
					list = append(list, text)
				}
			}
			prefill[field.Name] = list
		case []string:
			prefill[field.Name] = value
		}
	}
}

// Locale is the language and site translation lookup of the request.
func (c *FormContext) Locale() form.Locale {
	return form.Locale{Language: c.Language, Translate: c.Translate, TranslateIn: c.TranslateIn}
}

// Posted reports whether the submission belongs to the named form
// (pages with several forms).
func (c *FormContext) Posted(name string) bool {
	return c.Values.Get(form.FieldForm) == name
}

// SetFlow records the flow object for the visitor's flow cookie (0
// ends the flow). Handle does this for forms with Flow; controllers
// may use it for own multi-step logic.
func (c *FormContext) SetFlow(name string, objectID int64) {
	if c.result.Flows == nil {
		c.result.Flows = map[string]int64{}
	}
	c.result.Flows[name] = objectID
}

// failForm shows the errors on the form, or with OnError sends the
// visitor to the error page with the message as flash.
func (c *FormContext) failForm(definition *form.Definition, locale form.Locale, errs map[string]string) {
	page := definition.ErrorRedirect()
	if page == "" {
		for field, message := range errs {
			c.Fail(field, message)
		}
		return
	}
	message := errs[form.FormError]
	if message == "" || len(errs) > 1 {
		message = definition.Translate("invalid_summary", locale)
	}
	c.Flash(message)
	c.RedirectTo(page)
}

// Handle processes a submission of the form: bot checks, validation,
// Before hooks, object, e-mails, After hooks, success answer. Field
// errors redisplay the form with the entered values (or go to the
// OnError page). Flow steps update the flow object.
func (c *FormContext) Handle(definition *form.Definition, options ...FormOption) error {
	if definition == nil {
		return errors.New("site: Handle needs a definition")
	}
	if err := definition.Check(); err != nil {
		return err
	}
	collected := collectFormOptions(options)
	locale := definition.Localize(c.Locale())
	if !c.Posted(definition.Name()) {
		c.Fail(form.FormError, definition.Translate("invalid", locale))
		return nil
	}
	flow := definition.FlowSettings()
	var flowObject *FlowObject
	if flow != nil && collected.objectID == 0 {
		if current, ok := c.Flows[flow.Name]; ok && current.ID > 0 {
			flowObject = &current
		} else if flow.Start != "" {
			c.Flash(definition.Translate("flow_expired", locale))
			c.RedirectTo(flow.Start)
			return nil
		}
	}
	if c.Guard == nil {
		return errors.New("site: form protection unavailable")
	}
	flash, redirect := definition.Success()
	flash = locale.T(flash)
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
		c.failForm(definition, locale, map[string]string{form.FormError: definition.Translate(verdict.Error, locale)})
		return nil
	}
	result := definition.Validate(form.Input{Values: c.Values, Files: c.Files, Locale: locale})
	if !result.Valid() {
		c.failForm(definition, locale, result.Errors)
		return nil
	}
	submission := form.NewSubmission(definition.Name(), locale, result.Values)
	submission.ObjectID = collected.objectID
	if flowObject != nil {
		submission.ObjectID, submission.ObjectPath = flowObject.ID, flowObject.Path
	}
	failed, err := c.process(definition, submission, collected.objectID, flowObject)
	if err != nil {
		if definition.ErrorRedirect() == "" {
			return err
		}
		slog.ErrorContext(c, "form processing failed", "form", definition.Name(), "document", c.DocumentID, "error", err)
		c.Flash(definition.Translate("failed", locale))
		c.RedirectTo(definition.ErrorRedirect())
		return nil
	}
	if failed != nil {
		c.failForm(definition, locale, failed)
		return nil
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

// process runs hooks, assets, object, mails and the flow update. It
// returns field errors of a Before hook (nothing stored then).
func (c *FormContext) process(definition *form.Definition, submission *form.Submission, boundID int64, flowObject *FlowObject) (map[string]string, error) {
	for _, hook := range definition.BeforeHooks() {
		if err := hook(c, submission); err != nil {
			return nil, err
		}
		if errs := submission.Errors(); len(errs) > 0 {
			return errs, nil
		}
	}
	if err := c.storeFormAssets(definition, submission); err != nil {
		return nil, err
	}
	if !submission.SkipObject {
		if err := c.storeFormObject(definition, submission, boundID, flowObject); err != nil {
			return nil, err
		}
	}
	if !submission.SkipMails {
		if err := c.sendFormMails(definition, submission); err != nil {
			return nil, err
		}
	}
	for _, hook := range definition.AfterHooks() {
		if err := hook(c, submission); err != nil {
			return nil, err
		}
	}
	// Event bus: automations and subscribers react to the submission
	// (field values stay in the stored object, not in the event).
	EmitHostEvent(c, "form.submitted", map[string]any{"form": definition.Name(), "object_id": submission.ObjectID, "path": c.Path})
	if flow := definition.FlowSettings(); flow != nil {
		switch {
		case flow.Finish:
			if flow.Publish && submission.ObjectID > 0 {
				if c.Objects == nil {
					return nil, errors.New("site: form object service unavailable")
				}
				if err := c.Objects.Publish(c, submission.ObjectID); err != nil {
					return nil, fmt.Errorf("form %s: publish flow object: %w", definition.Name(), err)
				}
			}
			c.SetFlow(flow.Name, 0)
		case submission.ObjectID > 0:
			c.SetFlow(flow.Name, submission.ObjectID)
		}
	}
	return nil, nil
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

func (c *FormContext) storeFormObject(definition *form.Definition, submission *form.Submission, boundID int64, flowObject *FlowObject) error {
	target := definition.Object()
	if target == nil && boundID == 0 && flowObject == nil {
		return nil
	}
	if c.Objects == nil {
		return errors.New("site: form object service unavailable")
	}
	data, err := formObjectData(definition, submission.Values)
	if err != nil {
		return err
	}
	current := flowObject
	if current == nil && boundID > 0 {
		object, err := c.Objects.ByID(c, boundID)
		if err != nil {
			return fmt.Errorf("form %s: load bound object: %w", definition.Name(), err)
		}
		if object == nil {
			return fmt.Errorf("form %s: bound object %d not found or not published", definition.Name(), boundID)
		}
		base := object.Data
		if reader, ok := c.Objects.(WorkingObjectReader); ok {
			// ByID is the published view in one language. Writing it back
			// would drop drafts of the editors and the other languages.
			if base, err = reader.WorkingData(c, boundID); err != nil {
				return fmt.Errorf("form %s: load bound object: %w", definition.Name(), err)
			}
		}
		current = &FlowObject{ID: object.ID, Path: object.Path, Data: base}
	}
	if current != nil {
		merged := make(map[string]any, len(current.Data)+len(data))
		for key, value := range current.Data {
			merged[key] = value
		}
		for key, value := range data {
			merged[key] = value
		}
		if err := c.Objects.Update(c, current.ID, merged); err != nil {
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
	if custom := field.CustomType(); custom != nil && custom.Display != nil && value != nil {
		return custom.Display(value, field, locale)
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
		if len(field.Choices) > 0 {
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
		// An empty visitor address skips the confirmation; without any
		// configured recipient the document's own address is used.
		if len(recipients) == 0 && mail.ToField != "" {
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
			Recipients: recipients, Cc: mail.Cc, Bcc: mail.Bcc, ReplyTo: replyTo, Data: data,
			Attachments: attachments,
		}); err != nil {
			if mail.Optional {
				slog.ErrorContext(c, "form mail not sent", "form", definition.Name(), "error", err)
				continue
			}
			return err
		}
	}
	return nil
}
