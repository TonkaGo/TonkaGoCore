package admin_test

// Tests for the Phase 4 endpoints: PATCH objects, asset replace,
// chunked upload.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIPatchObject(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// A class with two fields.
	code, class := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/classes", token, map[string]any{
		"key": "PatchTest", "name": "PatchTest",
		"definition": map[string]any{
			"fields": []map[string]any{
				{"name": "title", "type": "input", "localized": true},
				{"name": "count", "type": "number"},
			},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create class = %d, %v", code, class)
	}

	code, object := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/objects", token, map[string]any{
		"key": "patch-obj", "class": "PatchTest", "kind": "object",
		"data": map[string]any{"title": map[string]any{"de": "Original"}, "count": "5"},
	})
	if code != http.StatusCreated {
		t.Fatalf("create object = %d, %v", code, object)
	}
	id := int(apiMap(t, object)["id"].(float64))

	// PATCH one field only.
	code, result := apiRequest(t, handler, cookies, http.MethodPatch, "/admin/api/v1/objects/"+itoa(id)+"?base_version=1", token, map[string]any{
		"title": map[string]any{"de": "Gepatcht"},
	})
	if code != http.StatusOK {
		t.Fatalf("patch = %d, %v", code, result)
	}
	if apiMap(t, result)["version"].(float64) < 2 {
		t.Fatalf("patch version = %v", result)
	}

	// The other field survived the merge.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/objects/"+itoa(id), token, nil)
	if code != http.StatusOK {
		t.Fatalf("get = %d", code)
	}
	restoredObject, ok := apiMap(t, detail)["object"].(map[string]any)
	if !ok {
		t.Fatalf("detail object missing: %v", detail)
	}
	objectData, ok := restoredObject["data"].(map[string]any)
	if !ok {
		t.Fatalf("object data missing: %v", object)
	}
	title, ok := objectData["title"].(map[string]any)
	if !ok || title["de"] != "Gepatcht" {
		t.Fatalf("title after patch = %v", objectData)
	}
	if objectData["count"] == nil {
		t.Fatal("count lost during patch")
	}
}

func TestAPIReplaceAsset(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	// Create a folder + upload a PNG.
	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "images"})
	if code != http.StatusCreated {
		t.Fatalf("folder = %d", code)
	}
	folderID := int(apiMap(t, folder)["id"].(float64))

	png := bytes.Join([][]byte{
		{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
		{0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R'},
		{0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x08, 0x08, 0x02, 0x00, 0x00, 0x00},
		{0x00, 0x00, 0x00, 0x00},
	}, []byte{})
	uploadRequest := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/upload", cookies, token,
		"multipart/form-data; boundary=tonkagoboundary", multipartBody("logo.png", "image/png", png, folderID))
	uploadRecorder := httptest.NewRecorder()
	handler.ServeHTTP(uploadRecorder, uploadRequest)
	if uploadRecorder.Code != http.StatusCreated {
		t.Fatalf("upload = %d, %s", uploadRecorder.Code, uploadRecorder.Body.String())
	}
	assetID := assetIDOf(uploadRecorder.Body.String())

	// Replace with a different PNG (same family).
	request := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/"+itoa(assetID)+"/replace", cookies, token,
		"multipart/form-data; boundary=tonkagoboundary", multipartBody("logo.png", "image/png", append(png, 0x00, 0x01), folderID))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("replace = %d, %s", recorder.Code, recorder.Body.String())
	}
	var replaced map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &replaced); err != nil {
		t.Fatalf("replace body: %v", err)
	}
	if int(replaced["id"].(float64)) != assetID {
		t.Fatalf("replace changed the id: %v", replaced["id"])
	}
	if replaced["path"] != "/images/logo.png" {
		t.Fatalf("path = %v", replaced["path"])
	}

	// The version history carries the replace.
	code, versions := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/assets/"+itoa(assetID)+"/versions", token, nil)
	if code != http.StatusOK {
		t.Fatalf("versions = %d", code)
	}
	list := versions.([]any)
	if len(list) != 2 {
		t.Fatalf("versions = %d, want 2", len(list))
	}
	newest := list[0].(map[string]any)
	if newest["kind"] != "replace" {
		t.Fatalf("newest kind = %v", newest["kind"])
	}
}

func TestAPIReplaceRefusesTypeChange(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "docs"})
	if code != http.StatusCreated {
		t.Fatalf("folder = %d", code)
	}
	folderID := int(apiMap(t, folder)["id"].(float64))

	png := bytes.Join([][]byte{
		{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
		{0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R'},
		{0x00, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x08, 0x08, 0x02, 0x00, 0x00, 0x00},
		{0x00, 0x00, 0x00, 0x00},
	}, []byte{})
	uploadRequest := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/upload", cookies, token,
		"multipart/form-data; boundary=tonkagoboundary", multipartBody("pic.png", "image/png", png, folderID))
	uploadRecorder := httptest.NewRecorder()
	handler.ServeHTTP(uploadRecorder, uploadRequest)
	if uploadRecorder.Code != http.StatusCreated {
		t.Fatalf("upload = %d, %s", uploadRecorder.Code, uploadRecorder.Body.String())
	}
	assetID := assetIDOf(uploadRecorder.Body.String())

	// Replace with a text file: type family change → 409.
	request := httptestRequest(t, http.MethodPost, "/admin/api/v1/assets/"+itoa(assetID)+"/replace", cookies, token,
		"multipart/form-data; boundary=tonkagoboundary", multipartBody("note.txt", "text/plain", []byte("hello world"), folderID))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("replace type change = %d, %s", recorder.Code, recorder.Body.String())
	}
}

func TestAPIChunkedUpload(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "big"})
	if code != http.StatusCreated {
		t.Fatalf("folder = %d", code)
	}
	folderID := int(apiMap(t, folder)["id"].(float64))

	// Three chunks of a text file.
	content := strings.Repeat("chunk-data-", 40)
	chunks := []string{content[:40], content[40:80], content[80:]}
	for index, chunk := range chunks {
		request := httptestRequest(t, http.MethodPost,
			"/admin/api/v1/assets/chunks?session=abcd1234efgh5678&complete=0",
			cookies, token, "multipart/form-data; boundary=tonkagoboundary",
			chunkFieldBody("chunk", "application/octet-stream", []byte(chunk), "index", itoa(index)))
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("chunk %d = %d, %s", index, recorder.Code, recorder.Body.String())
		}
	}

	// Finalize (filename + parent_id).
	request := httptestRequest(t, http.MethodPost,
		"/admin/api/v1/assets/chunks?session=abcd1234efgh5678&complete=1",
		cookies, token, "multipart/form-data; boundary=tonkagoboundary",
		twoFieldBody("filename", "big.txt", "parent_id", itoa(folderID)))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("finalize = %d, %s", recorder.Code, recorder.Body.String())
	}
	var asset map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &asset); err != nil {
		t.Fatalf("finalize body: %v", err)
	}
	if asset["path"] != "/big/big.txt" {
		t.Fatalf("path = %v", asset["path"])
	}
	if int(asset["size_bytes"].(float64)) != len(content) {
		t.Fatalf("size = %v, want %d", asset["size_bytes"], len(content))
	}
}

// twoFieldBody builds a multipart body with two text fields.
func twoFieldBody(key1, value1, key2, value2 string) string {
	return "--tonkagoboundary\r\n" +
		"Content-Disposition: form-data; name=\"" + key1 + "\"\r\n\r\n" +
		value1 + "\r\n--tonkagoboundary\r\n" +
		"Content-Disposition: form-data; name=\"" + key2 + "\"\r\n\r\n" +
		value2 + "\r\n--tonkagoboundary--\r\n"
}

// assetIDOf extracts the object/asset id from a JSON body.
func assetIDOf(body string) int {
	var parsed map[string]any
	_ = json.Unmarshal([]byte(body), &parsed)
	return int(parsed["id"].(float64))
}

// chunkFieldBody builds a multipart body with a file and one text field.
func chunkFieldBody(fieldName, contentType string, content []byte, extraKey, extraValue string) string {
	var builder strings.Builder
	builder.WriteString("--tonkagoboundary\r\n")
	builder.WriteString("Content-Disposition: form-data; name=\"" + extraKey + "\"\r\n\r\n")
	builder.WriteString(extraValue + "\r\n")
	builder.WriteString("--tonkagoboundary\r\n")
	builder.WriteString("Content-Disposition: form-data; name=\"file\"; filename=\"chunk\"\r\n")
	builder.WriteString("Content-Type: " + contentType + "\r\n\r\n")
	builder.Write(content)
	builder.WriteString("\r\n--tonkagoboundary--\r\n")
	return builder.String()
}

// multipartBody builds a multipart/form-data body with a file and an
// extra field (boundary "tonkagoboundary").
func multipartBody(filename, contentType string, content []byte, parentID int) string {
	var builder strings.Builder
	builder.WriteString("--tonkagoboundary\r\n")
	builder.WriteString("Content-Disposition: form-data; name=\"parent_id\"\r\n\r\n")
	builder.WriteString(itoa(parentID) + "\r\n")
	builder.WriteString("--tonkagoboundary\r\n")
	builder.WriteString("Content-Disposition: form-data; name=\"file\"; filename=\"" + filename + "\"\r\n")
	builder.WriteString("Content-Type: " + contentType + "\r\n\r\n")
	builder.Write(content)
	builder.WriteString("\r\n--tonkagoboundary--\r\n")
	return builder.String()
}
