package admin

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
)

func TestWritePreviewErrorTemplateMissing(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/admin/api/v1/documents/1/preview", nil)
	writePreviewError(rec, req, fmt.Errorf("render: %w", render.ErrTemplateMissing))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Template") || !strings.Contains(body, "nicht gefunden") {
		t.Fatalf("body = %q, want friendly template-missing message", body)
	}
}
