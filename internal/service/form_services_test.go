package service

import (
	"context"
	"encoding/json"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestApplyPlaceholders(t *testing.T) {
	data := map[string]any{
		"name":       "<b>Ada</b>",
		"loop":       "{{ name }}",
		"all_fields": template.HTML("<table></table>"),
		"multi":      "a\nb",
	}
	body := ApplyPlaceholders("<p>Hallo {{ name }} {{loop}} {{ all_fields }} {{ missing }} {{multi}}</p>", data, true)
	want := "<p>Hallo &lt;b&gt;Ada&lt;/b&gt; {{ name }} <table></table>  a<br>b</p>"
	if body != want {
		t.Fatalf("body = %q", body)
	}
	if subject := ApplyPlaceholders("Anfrage von {{ multi }} {{ all_fields }}", data, false); subject != "Anfrage von a b " {
		t.Fatalf("subject = %q", subject)
	}
	if untouched := ApplyPlaceholders("{{ name }}", nil, true); untouched != "{{ name }}" {
		t.Fatal("placeholders replaced without data")
	}
}

func TestFormSecurityHelpers(t *testing.T) {
	security, err := NewFormSecurity(strings.Repeat("s", 64))
	if err != nil {
		t.Fatal(err)
	}
	if security.HoneypotName("contact") == security.HoneypotName("newsletter") {
		t.Fatal("honeypot name not per form")
	}
	_, token, err := security.IssueToken("", "example.com", 1, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	issued, ok := TokenIssued(token)
	if !ok || issued.Unix() != 1_700_000_000 {
		t.Fatalf("issued = %v %v", issued, ok)
	}
	if security.JSToken("contact", token) == security.JSToken("other", token) {
		t.Fatal("js token not per form")
	}
}

func TestCaptchaVerify(t *testing.T) {
	answer := map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("secret") != "secret" || r.PostForm.Get("response") != "token" || r.PostForm.Get("remoteip") != "203.0.113.5" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	defer server.Close()
	captcha := NewCaptcha(CaptchaConfig{Provider: "recaptcha-v3", SiteKey: "site", Secret: "secret", MinScore: 0.6})
	captcha.verifyURL = server.URL
	verify := func() error {
		return captcha.Verify(context.Background(), "token", "203.0.113.5", "www.example.com:443", "contact")
	}
	answer = map[string]any{"success": true, "score": 0.9, "action": "contact", "hostname": "www.example.com"}
	if err := verify(); err != nil {
		t.Fatalf("valid token refused: %v", err)
	}
	for name, bad := range map[string]map[string]any{
		"failure":  {"success": false},
		"score":    {"success": true, "score": 0.3, "action": "contact", "hostname": "www.example.com"},
		"action":   {"success": true, "score": 0.9, "action": "login", "hostname": "www.example.com"},
		"hostname": {"success": true, "score": 0.9, "action": "contact", "hostname": "evil.example"},
		"no score": {"success": true, "action": "contact", "hostname": "www.example.com"},
	} {
		answer = bad
		if verify() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := captcha.Verify(context.Background(), "", "", "", "contact"); err == nil {
		t.Error("empty token accepted")
	}
	if NewCaptcha(CaptchaConfig{Provider: "turnstile", SiteKey: "k"}) != nil {
		t.Error("captcha without secret configured")
	}
	if widget := NewCaptcha(CaptchaConfig{Provider: "turnstile", SiteKey: "k", Secret: "s"}).Widget(); widget.ResponseField != "cf-turnstile-response" {
		t.Errorf("widget = %+v", widget)
	}
}

func TestFlowCookieSigning(t *testing.T) {
	security, err := NewFormSecurity(strings.Repeat("s", 64))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	value, err := security.SignFlows(map[string]int64{"lead": 7, "quiz": 9}, now)
	if err != nil {
		t.Fatal(err)
	}
	flows := security.VerifyFlows(value, now.Add(time.Hour))
	if flows["lead"] != 7 || flows["quiz"] != 9 {
		t.Fatalf("flows = %v", flows)
	}
	if security.VerifyFlows(value, now.Add(FlowLifetime()+time.Minute)) != nil {
		t.Fatal("expired flow cookie accepted")
	}
	tampered := value[:len(value)-1] + "0"
	if tampered == value {
		tampered = value[:len(value)-1] + "1"
	}
	if security.VerifyFlows(tampered, now) != nil {
		t.Fatal("tampered flow cookie accepted")
	}
	other, _ := NewFormSecurity(strings.Repeat("t", 64))
	if other.VerifyFlows(value, now) != nil {
		t.Fatal("flow cookie of another secret accepted")
	}
	if _, err := security.SignFlows(map[string]int64{"Bad Name": 1}, now); err == nil {
		t.Fatal("invalid flow name signed")
	}
}

func TestApplyPlaceholdersNested(t *testing.T) {
	data := map[string]any{
		"Object": map[string]any{"vorname": "Ada", "adresse": map[string]any{"ort": "Bern"}},
		"Email":  "ada@example.com",
	}
	got := ApplyPlaceholders("Hallo {{ Object.vorname }} aus {{Object.adresse.ort}} ({{ Email }}){{ Object }}{{ Object.fehlt }}", data, true)
	if got != "Hallo Ada aus Bern (ada@example.com)" {
		t.Fatalf("nested placeholders = %q", got)
	}
}

// A template reads its texts with .Doc.Editable, so placeholders have to be
// filled there too and values must not add markup.
func TestFillEditables(t *testing.T) {
	editable := func(kind, text string) core.DocumentEditable {
		raw, _ := json.Marshal(map[string]any{"text": text, "other": 1})
		return core.DocumentEditable{Name: kind, Type: kind, Data: raw}
	}
	data := map[string]any{"name": "<b>Ada</b>", "message": "a\nb", "all_fields": template.HTML("<table></table>")}
	source := []core.DocumentEditable{
		editable("input", "Hi {{ name }} {{ message }}"), editable("textarea", "{{ name }}: {{ message }}{{ all_fields }}{{ missing }}"),
		editable("wysiwyg", "<p>{{ name }} {{ message }}</p>{{ all_fields }}"), editable("link", "{{ name }}"),
	}
	want := []string{"Hi <b>Ada</b> a b", "<b>Ada</b>: a\nb", "<p>&lt;b&gt;Ada&lt;/b&gt; a<br>b</p><table></table>", "{{ name }}"}
	filled, err := fillEditables(source, data)
	if err != nil {
		t.Fatal(err)
	}
	for i, entry := range filled {
		var payload map[string]any
		if err := json.Unmarshal(entry.Data, &payload); err != nil || payload["text"] != want[i] || payload["other"] != float64(1) {
			t.Errorf("%s = %v, %v", entry.Type, payload, err)
		}
	}
	if !strings.Contains(string(source[0].Data), "{{ name }}") {
		t.Error("the stored text was changed")
	}
	if test, err := fillEditables(source, nil); err != nil || !strings.Contains(string(test[0].Data), "{{ name }}") {
		t.Errorf("a test send loses the placeholders: %v", err)
	}
}
