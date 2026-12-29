package form

import (
	"cmp"
	"html/template"
	"net/url"
	"strconv"
	"strings"
)

// AssetBase is the URL prefix of the form script and stylesheet.
const AssetBase = "/_tonkago/forms"

// CaptchaAction is the action a provider reports for a form. reCAPTCHA
// allows no hyphen in it, Turnstile at most 32 characters; form names
// allow both.
func CaptchaAction(name string) string {
	action := strings.ReplaceAll(name, "-", "_")
	return action[:min(len(action), 32)]
}

// CaptchaWidget describes the configured captcha for rendering.
type CaptchaWidget struct {
	// Provider: recaptcha-v3, recaptcha-v2, turnstile, hcaptcha.
	Provider string
	SiteKey  string
	// Script is the provider script URL.
	Script string
	// ResponseField is the request field carrying the captcha token.
	ResponseField string
}

// RenderState is what the host knows about this page request.
type RenderState struct {
	Token   string
	Values  url.Values
	Errors  map[string]string
	Prefill map[string]any
	Flash   string
	// Locale of the document (messages, button text, translation
	// keys in labels).
	Locale Locale
	// Honeypot is the per-form name of the trap field.
	Honeypot string
	// JSToken is copied into _js by the form script (RequireJS).
	JSToken string
	Captcha *CaptchaWidget
	// Brick is the id of the placed brick that shows the form ("" on a
	// page). It goes back with the submission and keeps ids unique.
	Brick string
	// Preview renders a disabled form (studio preview).
	Preview bool
	// Emitted tracks page-wide tags (scripts, stylesheet) so several
	// forms on one page include them once.
	Emitted map[string]bool
}

func (s RenderState) once(key string) bool {
	if s.Emitted == nil {
		return true
	}
	if s.Emitted[key] {
		return false
	}
	s.Emitted[key] = true
	return true
}

// posted reports values submitted for this form (redisplay after an
// error); otherwise prefill and defaults apply.
func (d *Definition) posted(state RenderState) bool {
	return state.Values != nil && state.Values.Get(FieldForm) == d.name
}

func (d *Definition) errorsFor(state RenderState) map[string]string {
	if d.posted(state) {
		return state.Errors
	}
	return nil
}

// Render returns the complete form.
func (d *Definition) Render(state RenderState) template.HTML {
	var b strings.Builder
	b.WriteString(string(d.RenderStart(state)))
	for _, field := range d.fields {
		b.WriteString(string(d.RenderField(field.Name, state)))
	}
	b.WriteString(string(d.RenderSubmit(state)))
	b.WriteString(string(d.RenderEnd(state)))
	return template.HTML(b.String())
}

const gridColumns = 12

// gridClass turns the grid on when at least one field has a width.
func (d *Definition) gridClass() string {
	for _, field := range d.fields {
		if field.Columns > 0 && field.Columns < gridColumns && field.Kind != KindHidden {
			return " tonkago-form--grid tonkago-form--from-" + string(cmp.Or(d.stack, StackMedium))
		}
	}
	return ""
}

// RenderStart opens the form: stylesheet, form tag, hidden security
// fields, flash and error summary.
func (d *Definition) RenderStart(state RenderState) template.HTML {
	state.Locale = d.Localize(state.Locale)
	var b strings.Builder
	if !d.unstyled && state.once("css") {
		b.WriteString(`<link rel="stylesheet" href="` + AssetBase + `.css">`)
	}
	class := "tonkago-form" + d.gridClass()
	if d.class != "" {
		class += " " + d.class
	}
	b.WriteString(`<form method="post" class="` + esc(class) + `" data-tonkago-form="` + esc(d.name) + `"`)
	if d.HasFiles() {
		b.WriteString(` enctype="multipart/form-data"`)
	}
	b.WriteString(` data-msg-summary="` + esc(d.message(nil, state.Locale, "invalid_summary")) + `"`)
	if d.security.RequireJS && state.JSToken != "" {
		b.WriteString(` data-js="` + esc(state.JSToken) + `"`)
	}
	if d.security.Captcha && state.Captcha != nil {
		b.WriteString(` data-captcha="` + esc(state.Captcha.Provider) + `" data-captcha-key="` + esc(state.Captcha.SiteKey) + `" data-captcha-field="` + esc(state.Captcha.ResponseField) + `" data-captcha-action="` + esc(CaptchaAction(d.name)) + `"`)
	}
	if state.Preview {
		b.WriteString(` data-preview="true"`)
	}
	b.WriteString(">")
	b.WriteString(`<input type="hidden" name="` + FieldToken + `" value="` + esc(state.Token) + `">`)
	b.WriteString(`<input type="hidden" name="` + FieldForm + `" value="` + esc(d.name) + `">`)
	if state.Brick != "" {
		b.WriteString(`<input type="hidden" name="` + FieldBrick + `" value="` + esc(state.Brick) + `">`)
	}
	if state.Flash != "" && !d.posted(state) {
		b.WriteString(`<p class="tonkago-form-flash" role="status">` + esc(state.Flash) + `</p>`)
	}
	errors := d.errorsFor(state)
	summary := errors[FormError]
	if summary == "" && len(errors) > 0 {
		summary = d.message(nil, state.Locale, "invalid_summary")
	}
	b.WriteString(`<p class="tonkago-form-alert" role="alert"`)
	if summary == "" {
		b.WriteString(` hidden`)
	}
	b.WriteString(`>` + esc(summary) + `</p>`)
	return template.HTML(b.String())
}

// FieldParts is one field split into its building blocks, so a template
// can lay them out on its own (like form_label / form_widget in Symfony):
//
//	{{ $f := .Form.Parts "email" }}
//	<div class="{{ $f.Class }}">{{ $f.Label }}{{ $f.Widget }}{{ $f.Help }}{{ $f.Error }}</div>
type FieldParts struct {
	Name     string
	ID       string // id of the input (the first one of a group)
	Kind     string
	Class    string // the classes Field puts on its wrapper
	Required bool
	Invalid  bool
	Value    string // current value (text kinds)
	// Label is the label element (a plain span for radio groups, which
	// the wrapper's legend replaces in Field).
	Label template.HTML
	// Widget is the input, select, textarea or the list of choices.
	Widget template.HTML
	// Help is the help paragraph (empty without help text).
	Help template.HTML
	// Error is the error paragraph; keep it even when empty, the
	// browser validation fills it.
	Error template.HTML

	whole  string // markup between wrapper and help, as Field renders it
	legend string // fieldset legend of groups
	group  bool
}

// RenderField returns one field with label, help and error.
func (d *Definition) RenderField(name string, state RenderState) template.HTML {
	state.Locale = d.Localize(state.Locale)
	parts := d.fieldParts(name, state)
	if parts == nil {
		return ""
	}
	if parts.Kind == string(KindHidden) {
		return parts.Widget
	}
	var b strings.Builder
	if parts.group {
		b.WriteString(`<fieldset class="` + esc(parts.Class) + `" id="` + esc(parts.ID) + `"` + d.messageAttributes(d.byName[name], state.Locale) + `>`)
		b.WriteString(parts.legend)
	} else {
		b.WriteString(`<div class="` + esc(parts.Class) + `">`)
	}
	b.WriteString(parts.whole)
	b.WriteString(string(parts.Help))
	b.WriteString(string(parts.Error))
	if parts.group {
		b.WriteString(`</fieldset>`)
	} else {
		b.WriteString(`</div>`)
	}
	return template.HTML(b.String())
}

// RenderParts returns the building blocks of one field (nil for an
// unknown field).
func (d *Definition) RenderParts(name string, state RenderState) *FieldParts {
	return d.fieldParts(name, state)
}

func (d *Definition) fieldParts(name string, state RenderState) *FieldParts {
	state.Locale = d.Localize(state.Locale)
	field, ok := d.byName[name]
	if !ok {
		return nil
	}
	id := "tf-" + d.name + "-" + field.Name
	if state.Brick != "" {
		id = "tf-" + state.Brick + "-" + d.name + "-" + field.Name
	}
	if field.Kind == KindHidden {
		input := template.HTML(`<input type="hidden" id="` + esc(id) + `" name="` + esc(field.Name) + `" value="` + esc(d.stringValue(field, state)) + `">`)
		return &FieldParts{Name: field.Name, ID: id, Kind: string(field.Kind), Widget: input}
	}
	errorText := d.errorsFor(state)[field.Name]
	class := "tonkago-form-field tonkago-form-field--" + string(field.Kind)
	if field.Required {
		class += " is-required"
	}
	if errorText != "" {
		class += " is-invalid"
	}
	if field.Columns > 0 && field.Columns < gridColumns {
		class += " tonkago-form-col-" + strconv.Itoa(field.Columns)
	}
	if field.Class != "" {
		class += " " + field.Class
	}
	parts := &FieldParts{
		Name: field.Name, ID: id, Kind: string(field.Kind), Class: class,
		Required: field.Required, Invalid: errorText != "",
		group: field.Kind == KindRadio || field.Kind == KindCheckboxes || (field.custom != nil && field.custom.Group),
	}
	labelText := esc(state.Locale.T(field.Label)) + requiredMark(field)
	if parts.group {
		parts.legend = `<legend>` + labelText + `</legend>`
		parts.Label = template.HTML(`<span class="tonkago-form-label">` + labelText + `</span>`)
	} else {
		parts.Label = template.HTML(`<label for="` + esc(id) + `">` + labelText + `</label>`)
	}
	describedBy := id + "-error"
	if field.Help != "" {
		describedBy = id + "-help " + describedBy
	}
	common := ` name="` + esc(field.Name) + `" aria-describedby="` + esc(describedBy) + `"`
	if errorText != "" {
		common += ` aria-invalid="true"`
	}
	if state.Preview {
		common += ` disabled`
	}
	var widget strings.Builder
	switch {
	case field.custom != nil:
		parts.Value = d.stringValue(field, state)
		widget.WriteString(d.renderCustom(field, state, id, common, parts.Invalid))
		parts.whole = widget.String()
		if !parts.group {
			parts.whole = string(parts.Label) + parts.whole
		}
	case field.Kind == KindCheckbox:
		var input strings.Builder
		input.WriteString(`<input type="checkbox" id="` + esc(id) + `" value="1"` + common)
		if d.boolValue(field, state) {
			input.WriteString(` checked`)
		}
		if field.Required {
			input.WriteString(` required`)
		}
		input.WriteString(d.messageAttributes(field, state.Locale) + `>`)
		widget.WriteString(input.String())
		parts.whole = `<label class="tonkago-form-check">` + input.String() + ` <span>` + labelText + `</span></label>`
	case field.Kind == KindRadio || field.Kind == KindCheckboxes:
		inputType := "radio"
		if field.Kind == KindCheckboxes {
			inputType = "checkbox"
		}
		selected := d.listValue(field, state)
		for i, choice := range field.Choices {
			widget.WriteString(`<label class="tonkago-form-check"><input type="` + inputType + `" id="` + esc(id+"-"+strconv.Itoa(i)) + `" value="` + esc(choice.Value) + `"` + common)
			if selected[choice.Value] {
				widget.WriteString(` checked`)
			}
			if field.Required && field.Kind == KindRadio {
				widget.WriteString(` required`)
			}
			widget.WriteString(`> <span>` + esc(state.Locale.T(choice.Label)) + `</span></label>`)
		}
		parts.whole = widget.String()
	case field.Kind == KindFile:
		widget.WriteString(`<input type="file" id="` + esc(id) + `"` + common + ` accept="` + esc(acceptList(field)) + `"`)
		if field.MaxFiles > 1 {
			widget.WriteString(` multiple`)
		}
		if field.Required {
			widget.WriteString(` required`)
		}
		widget.WriteString(` data-max-size="` + strconv.FormatInt(field.MaxSize, 10) + `" data-max-files="` + strconv.Itoa(field.MaxFiles) + `"`)
		widget.WriteString(` data-msg-file_type="` + esc(d.message(field, state.Locale, "file_type", readableAccept(field))) + `"`)
		widget.WriteString(` data-msg-file_size="` + esc(d.message(field, state.Locale, "file_size", HumanSize(field.MaxSize))) + `"`)
		widget.WriteString(` data-msg-file_count="` + esc(d.message(field, state.Locale, "file_count", strconv.Itoa(field.MaxFiles))) + `"`)
		widget.WriteString(d.messageAttributes(field, state.Locale) + `>`)
		if d.posted(state) && errorText == "" && len(d.errorsFor(state)) > 0 {
			// Browsers never keep a chosen file across a redisplay.
			widget.WriteString(`<p class="tonkago-form-help tonkago-form-reselect">` + esc(d.message(field, state.Locale, "file_again")) + `</p>`)
		}
		parts.whole = string(parts.Label) + widget.String()
	case field.Kind == KindSelect:
		widget.WriteString(`<select id="` + esc(id) + `"` + common)
		if field.Required {
			widget.WriteString(` required`)
		}
		widget.WriteString(d.messageAttributes(field, state.Locale) + `>`)
		current := d.stringValue(field, state)
		widget.WriteString(`<option value="">` + esc(placeholderOr(state.Locale.T(field.Placeholder), d.message(nil, state.Locale, "choose"))) + `</option>`)
		for _, choice := range field.Choices {
			widget.WriteString(`<option value="` + esc(choice.Value) + `"`)
			if choice.Value == current {
				widget.WriteString(` selected`)
			}
			widget.WriteString(`>` + esc(state.Locale.T(choice.Label)) + `</option>`)
		}
		widget.WriteString(`</select>`)
		parts.whole = string(parts.Label) + widget.String()
	default:
		attributes := common + d.constraintAttributes(field) + d.messageAttributes(field, state.Locale)
		if field.Placeholder != "" {
			attributes += ` placeholder="` + esc(state.Locale.T(field.Placeholder)) + `"`
		}
		if field.Autocomplete != "" {
			attributes += ` autocomplete="` + esc(field.Autocomplete) + `"`
		}
		value := d.stringValue(field, state)
		parts.Value = value
		if field.Kind == KindTextarea {
			widget.WriteString(`<textarea id="` + esc(id) + `" rows="6"` + attributes + `>` + esc(value) + `</textarea>`)
		} else {
			attributes += ` value="` + esc(value) + `"`
			if field.Kind == KindNumber {
				attributes += ` inputmode="decimal" step="any"`
			}
			widget.WriteString(`<input type="` + string(field.Kind) + `" id="` + esc(id) + `"` + attributes + `>`)
		}
		parts.whole = string(parts.Label) + widget.String()
	}
	parts.Widget = template.HTML(widget.String())
	if field.Help != "" {
		parts.Help = template.HTML(`<p class="tonkago-form-help" id="` + esc(id+"-help") + `">` + esc(state.Locale.T(field.Help)) + `</p>`)
	}
	hidden := ""
	if errorText == "" {
		hidden = ` hidden`
	}
	parts.Error = template.HTML(`<p class="tonkago-form-error" id="` + esc(id+"-error") + `"` + hidden + `>` + esc(errorText) + `</p>`)
	return parts
}

// RenderSubmit returns the submit button.
func (d *Definition) RenderSubmit(state RenderState) template.HTML {
	state.Locale = d.Localize(state.Locale)
	label := placeholderOr(state.Locale.T(d.submitLabel), d.message(nil, state.Locale, "submit"))
	disabled := ""
	if state.Preview {
		disabled = " disabled"
	}
	return template.HTML(`<div class="tonkago-form-actions"><button type="submit" class="tonkago-form-submit"` + disabled + `>` + esc(label) + `</button></div>`)
}

// RenderEnd adds honeypot, captcha and the JavaScript-check field,
// closes the form and includes the scripts.
func (d *Definition) RenderEnd(state RenderState) template.HTML {
	state.Locale = d.Localize(state.Locale)
	var b strings.Builder
	if d.security.Honeypot && state.Honeypot != "" {
		// Inline style on purpose: the trap must stay invisible even
		// when the theme does not load the form stylesheet.
		b.WriteString(`<div class="tonkago-form-hp" aria-hidden="true" style="position:absolute!important;left:-10000px!important;top:auto!important;width:1px!important;height:1px!important;overflow:hidden!important">`)
		b.WriteString(`<label>Website <input type="text" name="` + esc(state.Honeypot) + `" value="" tabindex="-1" autocomplete="off"></label></div>`)
	}
	if d.security.RequireJS {
		b.WriteString(`<input type="hidden" name="` + FieldJS + `" value="">`)
	}
	if d.security.Captcha && state.Captcha != nil && !state.Preview {
		widget := state.Captcha
		switch widget.Provider {
		case "recaptcha-v3":
			b.WriteString(`<input type="hidden" name="` + esc(widget.ResponseField) + `" value="">`)
		case "recaptcha-v2":
			b.WriteString(`<div class="g-recaptcha tonkago-form-captcha" data-sitekey="` + esc(widget.SiteKey) + `"></div>`)
		case "turnstile":
			b.WriteString(`<div class="cf-turnstile tonkago-form-captcha" data-sitekey="` + esc(widget.SiteKey) + `" data-action="` + esc(CaptchaAction(d.name)) + `"></div>`)
		case "hcaptcha":
			b.WriteString(`<div class="h-captcha tonkago-form-captcha" data-sitekey="` + esc(widget.SiteKey) + `"></div>`)
		}
		if widget.Script != "" && state.once("captcha") {
			b.WriteString(`<script src="` + esc(widget.Script) + `" async defer></script>`)
		}
	}
	b.WriteString(`</form>`)
	if state.once("js") {
		b.WriteString(`<script src="` + AssetBase + `.js" defer></script>`)
	}
	return template.HTML(b.String())
}

// constraintAttributes mirrors the server rules for the browser's
// pre-validation.
func (d *Definition) constraintAttributes(field *Field) string {
	var b strings.Builder
	if field.Required {
		b.WriteString(` required`)
	}
	maxLen := field.MaxLen
	if maxLen <= 0 {
		maxLen = defaultTextMax
		if field.Kind == KindTextarea {
			maxLen = defaultTextareaMax
		}
	}
	if field.Kind != KindNumber && field.Kind != KindDate {
		b.WriteString(` maxlength="` + strconv.Itoa(maxLen) + `"`)
		if field.MinLen > 0 {
			b.WriteString(` minlength="` + strconv.Itoa(field.MinLen) + `"`)
		}
	}
	if field.Min != nil {
		b.WriteString(` min="` + formatNumber(*field.Min) + `"`)
	}
	if field.Max != nil {
		b.WriteString(` max="` + formatNumber(*field.Max) + `"`)
	}
	if field.Kind == KindDate {
		if limit, ok := dateLimit(field.MinDate); ok {
			b.WriteString(` min="` + limit.Format("2006-01-02") + `"`)
		}
		if limit, ok := dateLimit(field.MaxDate); ok {
			b.WriteString(` max="` + limit.Format("2006-01-02") + `"`)
		}
	}
	if field.Pattern != nil {
		expression := strings.TrimSuffix(strings.TrimPrefix(field.Pattern.String(), `^(?:`), `)$`)
		b.WriteString(` data-pattern="` + esc(expression) + `"`)
	}
	return b.String()
}

// messageAttributes hand the localized messages to the form script.
func (d *Definition) messageAttributes(field *Field, locale Locale) string {
	var b strings.Builder
	for _, code := range []string{"required", "choice", "date", "email", "number", "tel", "url"} {
		if code != "required" && string(field.Kind) != code {
			continue
		}
		b.WriteString(` data-msg-` + code + `="` + esc(d.message(field, locale, code)) + `"`)
	}
	if field.MinLen > 0 {
		b.WriteString(` data-msg-min_len="` + esc(d.message(field, locale, "min_len", strconv.Itoa(field.MinLen))) + `"`)
	}
	if field.MaxLen > 0 {
		b.WriteString(` data-msg-max_len="` + esc(d.message(field, locale, "max_len", strconv.Itoa(field.MaxLen))) + `"`)
	}
	if field.Min != nil {
		b.WriteString(` data-msg-min="` + esc(d.message(field, locale, "min", formatNumber(*field.Min))) + `"`)
	}
	if field.Max != nil {
		b.WriteString(` data-msg-max="` + esc(d.message(field, locale, "max", formatNumber(*field.Max))) + `"`)
	}
	if field.Pattern != nil {
		text := locale.T(field.PatternText)
		if field.messages["pattern"] != "" || text == "" {
			text = d.message(field, locale, "pattern")
		}
		b.WriteString(` data-msg-pattern="` + esc(text) + `"`)
	}
	return b.String()
}

func (d *Definition) rawValue(field *Field, state RenderState) (any, bool) {
	if d.posted(state) {
		values := state.Values[field.Name]
		if field.Kind == KindCheckboxes {
			return values, true
		}
		if len(values) == 0 {
			if field.Kind == KindCheckbox {
				return false, true
			}
			return "", true
		}
		return values[0], true
	}
	if state.Prefill != nil {
		if value, ok := state.Prefill[field.Name]; ok {
			return value, true
		}
	}
	if field.Default != nil {
		return field.Default, true
	}
	return nil, false
}

func (d *Definition) stringValue(field *Field, state RenderState) string {
	value, _ := d.rawValue(field, state)
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return formatNumber(typed)
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case bool:
		if typed {
			return "1"
		}
	}
	return ""
}

func (d *Definition) boolValue(field *Field, state RenderState) bool {
	value, _ := d.rawValue(field, state)
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return typed != "" && typed != "0" && typed != "false"
	}
	return false
}

func (d *Definition) listValue(field *Field, state RenderState) map[string]bool {
	value, _ := d.rawValue(field, state)
	selected := map[string]bool{}
	switch typed := value.(type) {
	case string:
		if typed != "" {
			selected[typed] = true
		}
	case []string:
		for _, entry := range typed {
			selected[entry] = true
		}
	case []any:
		for _, entry := range typed {
			if text, ok := entry.(string); ok {
				selected[text] = true
			}
		}
	}
	return selected
}

func requiredMark(field *Field) string {
	if !field.Required {
		return ""
	}
	return `<span class="tonkago-form-required" aria-hidden="true">*</span>`
}

func placeholderOr(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func esc(value string) string { return template.HTMLEscapeString(value) }
