package form

import (
	"html/template"
	"net/url"
	"strconv"
	"strings"
)

// AssetBase is the URL prefix of the form script and stylesheet.
const AssetBase = "/_tonkago/forms"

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

// RenderStart opens the form: stylesheet, form tag, hidden security
// fields, flash and error summary.
func (d *Definition) RenderStart(state RenderState) template.HTML {
	var b strings.Builder
	if !d.unstyled && state.once("css") {
		b.WriteString(`<link rel="stylesheet" href="` + AssetBase + `.css">`)
	}
	class := "tonkago-form"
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
		b.WriteString(` data-captcha="` + esc(state.Captcha.Provider) + `" data-captcha-key="` + esc(state.Captcha.SiteKey) + `" data-captcha-field="` + esc(state.Captcha.ResponseField) + `"`)
	}
	if state.Preview {
		b.WriteString(` data-preview="true"`)
	}
	b.WriteString(">")
	b.WriteString(`<input type="hidden" name="` + FieldToken + `" value="` + esc(state.Token) + `">`)
	b.WriteString(`<input type="hidden" name="` + FieldForm + `" value="` + esc(d.name) + `">`)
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

// RenderField returns one field with label, help and error.
func (d *Definition) RenderField(name string, state RenderState) template.HTML {
	field, ok := d.byName[name]
	if !ok {
		return ""
	}
	id := "tf-" + d.name + "-" + field.Name
	if field.Kind == KindHidden {
		return template.HTML(`<input type="hidden" id="` + esc(id) + `" name="` + esc(field.Name) + `" value="` + esc(d.stringValue(field, state)) + `">`)
	}
	errorText := d.errorsFor(state)[field.Name]
	var b strings.Builder
	class := "tonkago-form-field tonkago-form-field--" + string(field.Kind)
	if field.Required {
		class += " is-required"
	}
	if errorText != "" {
		class += " is-invalid"
	}
	if field.Class != "" {
		class += " " + field.Class
	}
	group := field.Kind == KindRadio || field.Kind == KindCheckboxes
	if group {
		b.WriteString(`<fieldset class="` + esc(class) + `" id="` + esc(id) + `"` + d.messageAttributes(field, state.Locale) + `>`)
		b.WriteString(`<legend>` + esc(state.Locale.T(field.Label)) + requiredMark(field) + `</legend>`)
	} else {
		b.WriteString(`<div class="` + esc(class) + `">`)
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
	switch field.Kind {
	case KindCheckbox:
		checked := d.boolValue(field, state)
		b.WriteString(`<label class="tonkago-form-check"><input type="checkbox" id="` + esc(id) + `" value="1"` + common)
		if checked {
			b.WriteString(` checked`)
		}
		if field.Required {
			b.WriteString(` required`)
		}
		b.WriteString(d.messageAttributes(field, state.Locale) + `> <span>` + esc(state.Locale.T(field.Label)) + requiredMark(field) + `</span></label>`)
	case KindRadio, KindCheckboxes:
		inputType := "radio"
		if field.Kind == KindCheckboxes {
			inputType = "checkbox"
		}
		selected := d.listValue(field, state)
		for i, choice := range field.Choices {
			b.WriteString(`<label class="tonkago-form-check"><input type="` + inputType + `" id="` + esc(id+"-"+strconv.Itoa(i)) + `" value="` + esc(choice.Value) + `"` + common)
			if selected[choice.Value] {
				b.WriteString(` checked`)
			}
			if field.Required && field.Kind == KindRadio {
				b.WriteString(` required`)
			}
			b.WriteString(`> <span>` + esc(state.Locale.T(choice.Label)) + `</span></label>`)
		}
	case KindFile:
		b.WriteString(`<label for="` + esc(id) + `">` + esc(state.Locale.T(field.Label)) + requiredMark(field) + `</label>`)
		b.WriteString(`<input type="file" id="` + esc(id) + `"` + common + ` accept="` + esc(acceptList(field)) + `"`)
		if field.MaxFiles > 1 {
			b.WriteString(` multiple`)
		}
		if field.Required {
			b.WriteString(` required`)
		}
		b.WriteString(` data-max-size="` + strconv.FormatInt(field.MaxSize, 10) + `" data-max-files="` + strconv.Itoa(field.MaxFiles) + `"`)
		b.WriteString(` data-msg-file_type="` + esc(d.message(field, state.Locale, "file_type", readableAccept(field))) + `"`)
		b.WriteString(` data-msg-file_size="` + esc(d.message(field, state.Locale, "file_size", HumanSize(field.MaxSize))) + `"`)
		b.WriteString(` data-msg-file_count="` + esc(d.message(field, state.Locale, "file_count", strconv.Itoa(field.MaxFiles))) + `"`)
		b.WriteString(d.messageAttributes(field, state.Locale) + `>`)
		if d.posted(state) && errorText == "" && len(d.errorsFor(state)) > 0 {
			// Browsers never keep a chosen file across a redisplay.
			b.WriteString(`<p class="tonkago-form-help tonkago-form-reselect">` + esc(d.message(field, state.Locale, "file_again")) + `</p>`)
		}
	case KindSelect:
		b.WriteString(`<label for="` + esc(id) + `">` + esc(state.Locale.T(field.Label)) + requiredMark(field) + `</label>`)
		b.WriteString(`<select id="` + esc(id) + `"` + common)
		if field.Required {
			b.WriteString(` required`)
		}
		b.WriteString(d.messageAttributes(field, state.Locale) + `>`)
		current := d.stringValue(field, state)
		b.WriteString(`<option value="">` + esc(placeholderOr(state.Locale.T(field.Placeholder), d.message(nil, state.Locale, "choose"))) + `</option>`)
		for _, choice := range field.Choices {
			b.WriteString(`<option value="` + esc(choice.Value) + `"`)
			if choice.Value == current {
				b.WriteString(` selected`)
			}
			b.WriteString(`>` + esc(state.Locale.T(choice.Label)) + `</option>`)
		}
		b.WriteString(`</select>`)
	default:
		b.WriteString(`<label for="` + esc(id) + `">` + esc(state.Locale.T(field.Label)) + requiredMark(field) + `</label>`)
		attributes := common + d.constraintAttributes(field) + d.messageAttributes(field, state.Locale)
		if field.Placeholder != "" {
			attributes += ` placeholder="` + esc(state.Locale.T(field.Placeholder)) + `"`
		}
		if field.Autocomplete != "" {
			attributes += ` autocomplete="` + esc(field.Autocomplete) + `"`
		}
		value := d.stringValue(field, state)
		if field.Kind == KindTextarea {
			b.WriteString(`<textarea id="` + esc(id) + `" rows="6"` + attributes + `>` + esc(value) + `</textarea>`)
		} else {
			inputType := string(field.Kind)
			attributes += ` value="` + esc(value) + `"`
			if field.Kind == KindNumber {
				attributes += ` inputmode="decimal" step="any"`
			}
			b.WriteString(`<input type="` + inputType + `" id="` + esc(id) + `"` + attributes + `>`)
		}
	}
	if field.Help != "" {
		b.WriteString(`<p class="tonkago-form-help" id="` + esc(id+"-help") + `">` + esc(state.Locale.T(field.Help)) + `</p>`)
	}
	b.WriteString(`<p class="tonkago-form-error" id="` + esc(id+"-error") + `"`)
	if errorText == "" {
		b.WriteString(` hidden`)
	}
	b.WriteString(`>` + esc(errorText) + `</p>`)
	if group {
		b.WriteString(`</fieldset>`)
	} else {
		b.WriteString(`</div>`)
	}
	return template.HTML(b.String())
}

// RenderSubmit returns the submit button.
func (d *Definition) RenderSubmit(state RenderState) template.HTML {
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
			b.WriteString(`<div class="cf-turnstile tonkago-form-captcha" data-sitekey="` + esc(widget.SiteKey) + `" data-action="` + esc(d.name) + `"></div>`)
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
