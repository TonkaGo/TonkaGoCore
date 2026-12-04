package admin_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIAssetsLifecycle(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Create a folder.
	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{
		"kind": "folder", "filename": "images",
	})
	if code != http.StatusCreated {
		t.Fatalf("create folder = %d, %v", code, folder)
	}
	if apiMap(t, folder)["type"] != "folder" {
		t.Fatalf("folder = %v", folder)
	}

	// Upload a PNG into the folder (content-based type detection). The
	// minimal buffer carries the full IHDR chunk (13 data bytes + CRC).
	png := bytes.Join([][]byte{
		{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
		{0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R'},
		{0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x08, 0x08, 0x02, 0x00, 0x00, 0x00},
		{0x00, 0x00, 0x00, 0x00},
	}, []byte{})
	uploadBody := &strings.Builder{}
	boundary := "tonkagoboundary"
	_ = json.NewEncoder(uploadBody)
	mimeBody := "--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"parent_id\"\r\n\r\n1\r\n" +
		"--" + boundary + "\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"logo.png\"\r\n" +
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
	if asset["type"] != "image" || asset["path"] != "/images/logo.png" {
		t.Fatalf("asset = %v", asset)
	}
	if asset["width"] != float64(16) || asset["height"] != float64(8) {
		t.Fatalf("dimensions = %v", asset)
	}
	assetID := int(asset["id"].(float64))

	// Content roundtrip returns the original PNG bytes.
	contentRequest := httptestRequest(t, http.MethodGet, "/admin/api/v1/assets/"+itoa(assetID)+"/content", cookies, "", "", "")
	contentRecorder := httptest.NewRecorder()
	handler.ServeHTTP(contentRecorder, contentRequest)
	if contentRecorder.Code != http.StatusOK {
		t.Fatalf("content = %d", contentRecorder.Code)
	}
	if !bytes.Contains(contentRecorder.Body.Bytes(), png) {
		t.Fatalf("content does not match the upload (%d bytes)", contentRecorder.Body.Len())
	}
	if got := contentRecorder.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("content type = %q", got)
	}
	if got := contentRecorder.Header().Get("ETag"); got == "" {
		t.Fatal("etag missing")
	}

	// Versions: one upload version.
	code, versions := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/assets/"+itoa(assetID)+"/versions", "", nil)
	if code != http.StatusOK {
		t.Fatalf("versions = %d", code)
	}
	rows, _ := versions.([]any)
	if len(rows) != 1 {
		t.Fatalf("versions = %v", versions)
	}

	// Metadata update.
	code, updated := apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/assets/"+itoa(assetID)+"/metadata", token, map[string]any{
		"metadata": map[string]any{"alt": map[string]any{"de": "Logo"}, "title": "Logo"},
	})
	if code != http.StatusOK {
		t.Fatalf("metadata = %d, %v", code, updated)
	}

	// Folder with children refuses deletion.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/1", token, nil)
	if code != http.StatusConflict {
		t.Fatalf("delete folder = %d, want 409", code)
	}

	// Delete the asset.
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/"+itoa(assetID), token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/assets/"+itoa(assetID), "", nil)
	if code != http.StatusNotFound {
		t.Fatalf("after delete = %d, want 404", code)
	}

	// Anonymous access is refused.
	code, _ = apiRequest(t, handler, "", http.MethodGet, "/admin/api/v1/assets", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous list = %d, want 401", code)
	}
}

func itoa(value int) string {
	digits := "0123456789"
	if value == 0 {
		return "0"
	}
	var out []byte
	for value > 0 {
		out = append([]byte{digits[value%10]}, out...)
		value /= 10
	}
	return string(out)
}

func httptestRequest(t *testing.T, method, target, cookie, csrfToken, contentType, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	if cookie != "" {
		request.Header.Set("Cookie", cookie)
	}
	if csrfToken != "" {
		request.Header.Set("X-CSRF-Token", csrfToken)
	}
	return request
}
