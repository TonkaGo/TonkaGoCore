package admin_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The studio download panel's custom variant endpoint: session
// required, parameters validated, result delivered as an
// attachment named after the asset.
func TestAPIAssetDownloadVariant(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// A real decodable PNG (the imaging pipeline verifies checksums).
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 120, B: 60, A: 255})
		}
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	png := pngBuf.Bytes()
	boundary := "tonkagoboundary"
	mimeBody := "--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"photo.png\"\r\n" +
		"Content-Type: application/octet-stream\r\n\r\n" +
		string(png) + "\r\n--" + boundary + "--\r\n"
	request := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/upload", cookies, token,
		"multipart/form-data; boundary="+boundary, mimeBody)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("upload = %d, %s", recorder.Code, recorder.Body.String())
	}
	var asset map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &asset); err != nil {
		t.Fatalf("asset body: %v", err)
	}
	assetID := int(asset["id"].(float64))
	target := "/admin/api/v1/assets/" + itoa(assetID) + "/download"

	// Without a session the endpoint refuses (401 via the API guard).
	anon := httptestRequest(t, http.MethodGet, target+"?width=4&height=6&format=png", "", "", "", "")
	anonRecorder := httptest.NewRecorder()
	handler.ServeHTTP(anonRecorder, anon)
	if anonRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous download = %d, want 401", anonRecorder.Code)
	}

	// Missing/invalid parameters are rejected with 400.
	for _, suffix := range []string{"", "?width=0&height=6", "?width=4", "?width=abc&height=6"} {
		code, _ := apiRequest(t, handler, cookies, http.MethodGet, target+suffix, "", nil)
		if code != http.StatusBadRequest {
			t.Fatalf("download %q = %d, want 400", suffix, code)
		}
	}

	// A valid custom variant streams as an attachment.
	req := httptestRequest(t, http.MethodGet, target+"?width=4&height=6&mode=stretch&format=png&quality=90", cookies, "", "", "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("download = %d, %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type = %q", ct)
	}
	if disp := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(disp, "attachment;") || !strings.Contains(disp, "photo-4x6.png") {
		t.Fatalf("content-disposition = %q", disp)
	}
	if !bytes.HasPrefix(rec.Body.Bytes(), []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("body is not PNG (%d bytes)", rec.Body.Len())
	}
}
