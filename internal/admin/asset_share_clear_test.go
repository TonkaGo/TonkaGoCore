package admin_test

// Asset thumbnail clearing + share-via-notification endpoints.

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

func mustUpload(t *testing.T, handler http.Handler, cookies, token, filename, contentType string, content []byte, folderID int) int {
	t.Helper()
	request := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/upload", cookies, token,
		"multipart/form-data; boundary=tonkagoboundary", multipartBody(filename, contentType, content, folderID))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("upload %s = %d, %s", filename, recorder.Code, recorder.Body.String())
	}
	return assetIDOf(recorder.Body.String())
}

func png1x1Bytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestAPIClearAssetThumbnails(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "pics"})
	if code != http.StatusCreated {
		t.Fatalf("folder = %d", code)
	}
	folderID := int(apiMap(t, folder)["id"].(float64))

	imageID := mustUpload(t, handler, cookies, token, "pic.png", "image/png", png1x1Bytes(t), folderID)
	preview := func(tag string) *httptest.ResponseRecorder {
		request := httptestRequest(t, http.MethodGet, "/admin/api/v1/assets/"+itoa(imageID)+"/thumb/thumb", cookies, "", "", "")
		request.Header.Set("If-None-Match", tag)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, request)
		return rec
	}
	if tag := preview("").Header().Get("ETag"); tag == "" || preview(tag).Code != 304 {
		t.Fatal("studio thumbnail revalidation failed")
	}
	getThumb := func() int {
		request := httptestRequest(t, http.MethodGet, "/admin/api/v1/assets/"+itoa(imageID)+"/thumb/thumb", cookies, "", "", "")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if code := getThumb(); code != http.StatusOK {
		t.Fatalf("thumb = %d, want 200", code)
	}

	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(imageID)+"/thumbnails", token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("clear thumbnails = %d, want 204", code)
	}
	// Regenerates lazily on the next request.
	if code := getThumb(); code != http.StatusOK {
		t.Fatalf("thumb after clear = %d, want 200", code)
	}

	// Folders and plain files have no thumbnails to clear.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(folderID)+"/thumbnails", token, nil)
	if code != http.StatusConflict {
		t.Fatalf("clear folder thumbnails = %d, want 409", code)
	}
	textID := mustUpload(t, handler, cookies, token, "note.txt", "text/plain", []byte("hello"), folderID)
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(textID)+"/thumbnails", token, nil)
	if code != http.StatusConflict {
		t.Fatalf("clear text thumbnails = %d, want 409", code)
	}
}

func TestAPIShareAssetViaNotification(t *testing.T) {
	handler, auth, db, state := testState(t)
	state.Notifications = service.NewNotificationsService(store.NewNotifications(db.Queries()))
	state.Assets.SetSharing(state.Notifications, store.NewUsers(db.Queries()))
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	target, err := auth.CreateUser(db.Ctx, "sharereceiver", "share@example.com", "Korrekt-Pferd-42-Batterie!", "Receiver", false)
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "shared"})
	if code != http.StatusCreated {
		t.Fatalf("folder = %d", code)
	}
	folderID := int(apiMap(t, folder)["id"].(float64))
	assetID := mustUpload(t, handler, cookies, token, "note.txt", "text/plain", []byte("hello"), folderID)

	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets/"+itoa(assetID)+"/share", token, map[string]any{
		"usernames": []string{"sharereceiver", "nosuchuser"},
		"message":   "schau mal",
	})
	if code != http.StatusOK {
		t.Fatalf("share = %d, want 200: %v", code, body)
	}
	result := apiMap(t, body)
	if int(result["sent"].(float64)) != 1 {
		t.Fatalf("sent = %v, want 1", result["sent"])
	}
	missing, _ := result["missing"].([]any)
	if len(missing) != 1 || missing[0] != "nosuchuser" {
		t.Fatalf("missing = %v, want [nosuchuser]", result["missing"])
	}

	var title, bodyText, kind string
	err = db.Pool.QueryRow(db.Ctx,
		"SELECT title, body, kind FROM notifications WHERE user_id = $1 ORDER BY id DESC LIMIT 1", target.ID).Scan(&title, &bodyText, &kind)
	if err != nil {
		t.Fatalf("notification row: %v", err)
	}
	if title != "note.txt" || kind != "asset_shared" {
		t.Fatalf("notification = (%q, %q), want title note.txt kind asset_shared", title, kind)
	}
	if bodyText != "/shared/note.txt\n\nschau mal" {
		t.Fatalf("notification body = %q", bodyText)
	}

	code, _ = apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets/"+itoa(assetID)+"/share", token, map[string]any{
		"usernames": []string{},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("share empty = %d, want 400", code)
	}
}
