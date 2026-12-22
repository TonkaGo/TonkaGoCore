package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

func testState(t *testing.T, databaseURL string) *service.AppState {
	t.Helper()
	config := service.Config{
		DatabaseURL:    databaseURL,
		BindAddr:       "127.0.0.1:0",
		MaxConnections: 1,
		SessionSecret:  "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		DataDir:        t.TempDir(),
	}
	// auth and sessions are nil here: the health routes do not use them.
	pool, err := store.Connect(context.Background(), databaseURL, 1)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	return service.NewAppState(config, pool, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}

func TestPublicThumbnailResponsiveVariantAndDownloadHeader(t *testing.T) {
	db := dbtest.New(t)
	binaryStore, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	users := store.NewUsers(db.Queries())
	auth := service.NewAuthService(users, store.NewAccess(db.Queries()))
	user, err := auth.CreateUser(db.Ctx, "thumb-admin", "thumb-admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	assets := service.NewAssetService(store.NewAssets(db.Pool, db.Queries()), store.NewAssets(db.Pool, db.Queries()), binaryStore)
	imageData := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			imageData.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, imageData); err != nil {
		t.Fatal(err)
	}
	asset, err := assets.Upload(db.Ctx, core.UserAccess{IsAdmin: true}, user.ID, nil, "responsive.png", bytes.NewReader(imageBytes.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	thumbnails := service.NewThumbnailConfigService(store.NewThumbnailConfigs(db.Queries()))
	downloadVariant := true
	if _, err := thumbnails.Create(db.Ctx, core.UserAccess{IsAdmin: true}, core.ThumbnailConfig{
		Name: "responsive", Width: 4, Height: 4, Mode: core.ThumbnailModeStretch,
		Format: core.ThumbnailFormatPng, Quality: 82, HighResolution: 2, PreserveAnimation: true,
		Responsive: []core.ThumbnailResponsiveVariant{{
			Media: "(max-width: 600px)", Width: 2, Height: 3,
			Options: &core.ThumbnailResponsiveOptions{Downloadable: &downloadVariant},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	state := testState(t, db.URL)
	state.Assets = assets
	state.Thumbnails = thumbnails
	handler := web.Router(state, nil)

	// Without a published reference the public thumbnail route must
	// not serve the image (draft-only assets stay behind the session;
	// the studio preview uses the protected endpoint).
	{
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/thumb/responsive/%d", asset.ID), nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("unreferenced public thumbnail = %d, want 404", recorder.Code)
		}
	}

	// Publish a document referencing the asset → public thumbnails open.
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	documents.SetBrickAssets(assets)
	sites, err := documents.ListSites(db.Ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	page, err := documents.Create(db.Ctx, core.UserAccess{IsAdmin: true}, user.ID, core.NewDocument{
		SiteID: sites[0].ID,
		Key:    "thumb-page", Type: core.DocumentTypeDocument, Template: "site/documents/default.html", Language: "de",
	})
	if err != nil {
		t.Fatal(err)
	}
	editables := []core.DocumentEditable{{
		Name: "hero", Type: "image",
		Data: json.RawMessage(fmt.Sprintf(`{"asset_id":%d}`, asset.ID)),
	}}
	if _, err := documents.SaveEditables(db.Ctx, core.UserAccess{IsAdmin: true}, user.ID, page.ID, editables); err != nil {
		t.Fatal(err)
	}
	if _, err := documents.Publish(db.Ctx, core.UserAccess{IsAdmin: true}, user.ID, page.ID, editables); err != nil {
		t.Fatal(err)
	}
	// The publish indexed the asset reference (content_references, live):
	// that index is what the public thumbnail check reads.
	state.Documents = documents

	recorder := httptest.NewRecorder()
	path := fmt.Sprintf("/thumb/responsive/%d?variant=0", asset.ID)
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "image/png" ||
		recorder.Header().Get("Content-Disposition") != `attachment; filename="thumbnail.png"` {
		t.Fatalf("responsive thumbnail response: status=%d headers=%v", recorder.Code, recorder.Header())
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil || config.Width != 4 || config.Height != 6 {
		t.Fatalf("responsive result dimensions: %+v, %v", config, err)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/thumb/responsive/%d", asset.ID), nil))
	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Disposition") != "" {
		t.Fatalf("base thumbnail should not be downloadable: status=%d headers=%v", recorder.Code, recorder.Header())
	}
	config, _, err = image.DecodeConfig(bytes.NewReader(recorder.Body.Bytes()))
	if err != nil || config.Width != 8 || config.Height != 8 {
		t.Fatalf("configured density changed: dimensions=%+v, error=%v", config, err)
	}
	for _, tc := range []struct {
		query  string
		width  int
		height int
	}{
		{"?density=1", 4, 4},
		{"?density=2", 8, 8},
		{"?variant=0&density=2", 4, 6},
	} {
		recorder = httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/thumb/responsive/%d%s", asset.ID, tc.query), nil))
		result, _, decodeErr := image.DecodeConfig(bytes.NewReader(recorder.Body.Bytes()))
		if recorder.Code != http.StatusOK || decodeErr != nil || result.Width != tc.width || result.Height != tc.height {
			t.Fatalf("%s: status=%d, dimensions=%+v, error=%v", tc.query, recorder.Code, result, decodeErr)
		}
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/thumb/responsive/%d?density=100", asset.ID), nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("invalid density: status=%d", recorder.Code)
	}
	get := func(tag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if tag != "" {
			req.Header.Set("If-None-Match", tag)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	first := get("")
	tag := first.Header().Get("ETag")
	if tag == "" || first.Header().Get("Cache-Control") != "private, no-cache, must-revalidate" {
		t.Fatal(first.Header())
	}
	if same := get(tag); same.Code != 304 || same.Body.Len() != 0 {
		t.Fatalf("unchanged image: %d", same.Code)
	}
	saved, err := thumbnails.GetByName(db.Ctx, "responsive")
	if err != nil || saved == nil {
		t.Fatal(err)
	}
	if service.AutomaticThumbnailDensity(*saved, 0, asset) {
		t.Fatal("automatic density overrides explicit multiplier")
	}
	snapshot := store.PageSnapshot(db.Ctx, db.Pool)
	saved.Responsive[0].Width = 4
	saved.Responsive[0].Height = 2
	saved.Responsive[0].Options.HighResolution = 1.5
	if _, err = thumbnails.Update(db.Ctx, core.UserAccess{IsAdmin: true}, *saved); err != nil {
		t.Fatal(err)
	}
	if store.PageCurrent(db.Ctx, db.Pool, snapshot, []string{"shared"}) {
		t.Fatal("thumbnail edit must invalidate cached HTML")
	}
	changed := get(tag)
	size, _, err := image.DecodeConfig(bytes.NewReader(changed.Body.Bytes()))
	next := changed.Header().Get("ETag")
	if err != nil || changed.Code != 200 || next == tag || next == "" || size.Width != 6 || size.Height != 3 {
		t.Fatal(changed.Code, size, err, next)
	}
	if get(next).Code != 304 {
		t.Fatal("updated image not reused")
	}
	if _, err = documents.Unpublish(db.Ctx, core.UserAccess{IsAdmin: true}, user.ID, page.ID); err != nil {
		t.Fatal(err)
	}
	if blocked := get(next); blocked.Code != 404 || blocked.Header().Get("ETag") != "" {
		t.Fatal("unpublished thumbnail was reused", blocked.Code)
	}

}

func TestHealthzReturnsOK(t *testing.T) {
	handler := web.Router(testState(t, "postgres://unused"), nil)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if body := recorder.Body.String(); body != "ok" {
		t.Fatalf("body = %q", body)
	}
}

func TestReadyzReportsDatabaseHealth(t *testing.T) {
	db := dbtest.New(t)

	// Reachable database.
	handler := web.Router(testState(t, db.URL), nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if body := recorder.Body.String(); body != "ready" {
		t.Fatalf("body = %q", body)
	}

	// Unreachable database (nothing listens on port 1).
	handler = web.Router(testState(t, "postgres://tonkago:tonkago@127.0.0.1:1/none"), nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
	if body := recorder.Body.String(); body != "not ready" {
		t.Fatalf("body = %q", body)
	}
}
