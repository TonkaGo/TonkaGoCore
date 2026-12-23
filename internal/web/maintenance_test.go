package web

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func maintenanceAnswer(t *testing.T, themes *render.ThemeResolver, lock *service.Maintenance, method, path string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	site := &core.Site{ID: 1, Key: "shop", Name: "Shop", DefaultLanguage: "it"}
	server := MaintenanceServer(service.Config{DataDir: t.TempDir()}, themes, func(string) (*core.Site, *service.Maintenance) { return site, lock })
	request, recorder := httptest.NewRequest(method, path, nil), httptest.NewRecorder()
	for name, value := range header {
		request.Header.Set(name, value)
	}
	server.ServeHTTP(recorder, request)
	return recorder
}

func TestMaintenancePageLanguageAndEscaping(t *testing.T) {
	lock := &service.Maintenance{Enabled: true, Texts: map[string]service.MaintenanceText{
		"de": {Title: `<script>alert(1)</script>`, Text: "Zeile 1\nZeile 2"}, "de_ch": {Title: "Grüezi"}, "nl": {Title: "Even geduld"},
	}}
	for name, test := range map[string]struct{ path, accept, want string }{
		"address wins":        {"/fr/page", "de", "Nous revenons bientôt"},
		"browser":             {"/page", "es-MX,en;q=0.5", "Volvemos enseguida"},
		"region":              {"/page", "de-CH", "Grüezi"},
		"own language":        {"/page", "nl", "Even geduld"},
		"unknown, then site":  {"/page", "ja", "Torniamo subito"},
		"escaped":             {"/de", "", "&lt;script&gt;alert(1)&lt;/script&gt;"},
		"missing own text":    {"/page", "de-CH", "Diese Website wird gerade gewartet."},
		"studio is down, too": {"/admin/login", "en", "We will be right back"},
	} {
		got := maintenanceAnswer(t, nil, lock, http.MethodGet, test.path, map[string]string{"Accept-Language": test.accept})
		if got.Code != http.StatusServiceUnavailable || !strings.Contains(got.Body.String(), test.want) || strings.Contains(got.Body.String(), "<script>alert") {
			t.Errorf("%s: %d %s", name, got.Code, got.Body)
		}
		if got.Header().Get("Cache-Control") != "no-store" || got.Header().Get("Retry-After") != "30" {
			t.Errorf("%s: headers %v", name, got.Header())
		}
	}
	if got := maintenanceAnswer(t, nil, nil, http.MethodPost, "/", nil); got.Code != http.StatusServiceUnavailable {
		t.Errorf("form = %d", got.Code)
	}
	if got := maintenanceAnswer(t, nil, nil, http.MethodGet, "/healthz", nil); got.Code != http.StatusOK {
		t.Errorf("health = %d", got.Code)
	}
	if got := maintenanceAnswer(t, nil, nil, http.MethodHead, "/", nil); got.Code != http.StatusServiceUnavailable || got.Body.Len() != 0 {
		t.Errorf("head = %d %q", got.Code, got.Body)
	}
	if got := maintenanceAnswer(t, nil, nil, http.MethodGet, "/", map[string]string{"Accept": "application/json"}); !strings.HasPrefix(got.Body.String(), `{"error":{"code":"maintenance"`) {
		t.Errorf("json = %s", got.Body)
	}
}

func TestMaintenanceEnd(t *testing.T) {
	soon, over := time.Now().Add(2*time.Hour), time.Now().Add(-time.Hour)
	got := maintenanceAnswer(t, nil, &service.Maintenance{Until: &soon}, http.MethodGet, "/en", nil)
	if !strings.Contains(got.Body.String(), "Expected end: <time") || len(got.Header().Get("Retry-After")) != 4 {
		t.Errorf("end: %v %s", got.Header(), got.Body)
	}
	got = maintenanceAnswer(t, nil, &service.Maintenance{Until: &over}, http.MethodGet, "/en", nil)
	if strings.Contains(got.Body.String(), "<time") || got.Header().Get("Retry-After") != "30" {
		t.Errorf("an end in the past shows: %s", got.Body)
	}
}

func TestMaintenanceTemplateOfTheTheme(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "site"), 0o750); err != nil {
		t.Fatal(err)
	}
	write := func(content string) *render.ThemeResolver {
		if err := os.WriteFile(filepath.Join(dir, "site", "maintenance.html"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return render.NewThemeResolver(nil, dir)
	}
	lock := &service.Maintenance{Texts: map[string]service.MaintenanceText{"en": {Title: "<b>"}}}
	got := maintenanceAnswer(t, write(`own {{ .SiteName }} {{ .Language }} {{ .Title }}`), lock, http.MethodGet, "/en", nil)
	if got.Body.String() != "own Shop en &lt;b&gt;" {
		t.Errorf("template = %s", got.Body)
	}
	got = maintenanceAnswer(t, write(`{{ .Missing }}`), nil, http.MethodGet, "/en", nil)
	if got.Code != http.StatusServiceUnavailable || !strings.Contains(got.Body.String(), "We will be right back") {
		t.Errorf("a broken template must fall back: %s", got.Body)
	}
}
