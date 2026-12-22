package admin_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestTranslationImportRejectsDifferentDomain(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	send := func(domain, contents string) *httptest.ResponseRecorder {
		t.Helper()
		var payload bytes.Buffer
		writer := multipart.NewWriter(&payload)
		file, err := writer.CreateFormFile("file", "translations.csv")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/api/v1/translations/import?domain="+domain, &payload)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-CSRF-Token", token)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}
	rejected := send("studio", "domain;key;de\nshop;Hello;Hallo\n")
	if rejected.Code != http.StatusBadRequest {
		t.Fatalf("mismatch = %d: %s", rejected.Code, rejected.Body.String())
	}
	accepted := send("shop", "domain;key;de\nshop;Hello;Hallo\n")
	if accepted.Code != http.StatusOK || !strings.Contains(accepted.Body.String(), `"imported":1`) {
		t.Fatalf("matching = %d: %s", accepted.Code, accepted.Body.String())
	}
	legacy := send("studio", "key;de\nHello;Studio\n")
	if legacy.Code != http.StatusOK || !strings.Contains(legacy.Body.String(), `"imported":1`) {
		t.Fatalf("legacy = %d: %s", legacy.Code, legacy.Body.String())
	}
}

func TestTranslationCatalogsEndpoint(t *testing.T) {
	handler, auth, db, state := testState(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loggedInAPISession(t, handler)
	request := func(method, path string, body io.Reader) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("X-CSRF-Token", token)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}

	state.TranslationCatalogs = []core.Translation{
		{Domain: "studio", Key: "common.cancel", Language: "en", Text: "Cancel"},
		{Domain: "studio", Key: "common.cancel", Language: "de", Text: "Abbrechen"},
	}

	rows := request(http.MethodGet, "/admin/api/v1/translations/catalogs", nil)
	if rows.Code != http.StatusOK || !strings.Contains(rows.Body.String(), `"key":"common.cancel"`) {
		t.Fatalf("catalogs = %d: %s", rows.Code, rows.Body.String())
	}

	// Deleting a catalog key is rejected; editing stays allowed.
	deleted := request(http.MethodDelete, "/admin/api/v1/translations?domain=studio&key=common.cancel", nil)
	if deleted.Code != http.StatusConflict {
		t.Fatalf("catalog delete = %d: %s", deleted.Code, deleted.Body.String())
	}
	saved := request(http.MethodPost, "/admin/api/v1/translations", strings.NewReader(
		`{"domain":"studio","key":"common.cancel","language":"de","text":"Abbrechen (geaendert)"}`))
	if saved.Code != http.StatusNoContent {
		t.Fatalf("catalog edit = %d: %s", saved.Code, saved.Body.String())
	}

	// Overwrite restores the shipped text.
	installed := request(http.MethodPost, "/admin/api/v1/translations/catalogs?overwrite=true", nil)
	if installed.Code != http.StatusOK || !strings.Contains(installed.Body.String(), `"installed"`) {
		t.Fatalf("overwrite = %d: %s", installed.Code, installed.Body.String())
	}
	restored := request(http.MethodGet, "/admin/api/v1/translations?domain=studio&language=de", nil)
	if restored.Code != http.StatusOK || !strings.Contains(restored.Body.String(), `"text":"Abbrechen"`) {
		t.Fatalf("restored = %d: %s", restored.Code, restored.Body.String())
	}
}
