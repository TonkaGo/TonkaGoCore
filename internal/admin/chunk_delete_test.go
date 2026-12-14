package admin_test

// Cancellation of a chunked upload: the DELETE endpoint discards the
// staged chunks so an aborted upload leaves no remnants behind.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIChunkDeleteDiscardsSession(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	const session = "deletetest1234"

	// Stage one chunk.
	request := httptestRequest(t, http.MethodPost,
		"/admin/api/v1/assets/chunks?session="+session+"&complete=0",
		cookies, token, "multipart/form-data; boundary=tonkagoboundary",
		chunkFieldBody("chunk", "application/octet-stream", []byte("partial-data"), "index", "0"))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("chunk = %d, %s", recorder.Code, recorder.Body.String())
	}

	// Without a session the delete is refused.
	code, _ := apiRequest(t, handler, "", http.MethodDelete, "/admin/api/v1/assets/chunks?session="+session, "", nil)
	if code == http.StatusNoContent {
		t.Fatalf("unauthenticated delete = %d, want refusal", code)
	}

	// Authenticated delete discards the session (idempotent).
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/chunks?session="+session, token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete = %d, want 204", code)
	}
	code, _ = apiRequest(t, handler, cookies, http.MethodDelete, "/admin/api/v1/assets/chunks?session="+session, token, nil)
	if code != http.StatusNoContent {
		t.Fatalf("delete again = %d, want 204", code)
	}

	// Finalizing afterwards must not create an asset from the
	// discarded chunks.
	request = httptestRequest(t, http.MethodPost,
		"/admin/api/v1/assets/chunks?session="+session+"&complete=1",
		cookies, token, "multipart/form-data; boundary=tonkagoboundary",
		twoFieldBody("filename", "big.txt", "parent_id", ""))
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusCreated {
		t.Fatalf("finalize after delete = %d, want no asset", recorder.Code)
	}
}

// Chunked replace: finalize with replace_id swaps the file content
// of an existing asset (same chunk stream as a fresh upload).
func TestAPIChunkedReplace(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	code, folder := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/assets", token, map[string]any{"kind": "folder", "filename": "repl"})
	if code != http.StatusCreated {
		t.Fatalf("folder = %d", code)
	}
	folderID := int(apiMap(t, folder)["id"].(float64))
	assetID := mustUpload(t, handler, cookies, token, "note.txt", "text/plain", []byte("original"), folderID)

	const session = "replacetest1234"
	content := "replaced-content-in-two-chunks"
	parts := []string{content[:15], content[15:]}
	for index, part := range parts {
		sum := sha256.Sum256([]byte(part))
		var body strings.Builder
		body.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"index\"\r\n\r\n" + itoa(index) + "\r\n")
		body.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"checksum\"\r\n\r\n" + hex.EncodeToString(sum[:]) + "\r\n")
		body.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"chunk\"\r\nContent-Type: application/octet-stream\r\n\r\n")
		body.WriteString(part)
		body.WriteString("\r\n--tonkagoboundary--\r\n")
		request := httptestRequest(t, http.MethodPost,
			"/admin/api/v1/assets/chunks?session="+session+"&complete=0",
			cookies, token, "multipart/form-data; boundary=tonkagoboundary", body.String())
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("chunk %d = %d, %s", index, recorder.Code, recorder.Body.String())
		}
	}

	var fin strings.Builder
	fin.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"filename\"\r\n\r\nnote.txt\r\n")
	fin.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"replace_id\"\r\n\r\n" + itoa(assetID) + "\r\n")
	fin.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"size\"\r\n\r\n" + itoa(len(content)) + "\r\n")
	fin.WriteString("--tonkagoboundary--\r\n")
	request := httptestRequest(t, http.MethodPost,
		"/admin/api/v1/assets/chunks?session="+session+"&complete=1",
		cookies, token, "multipart/form-data; boundary=tonkagoboundary", fin.String())
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("finalize replace = %d, %s", recorder.Code, recorder.Body.String())
	}
	if got := assetIDOf(recorder.Body.String()); got != assetID {
		t.Fatalf("replace asset id = %d, want %d", got, assetID)
	}

	contentReq := httptestRequest(t, http.MethodGet, "/admin/api/v1/assets/"+itoa(assetID)+"/content", cookies, "", "", "")
	contentRec := httptest.NewRecorder()
	handler.ServeHTTP(contentRec, contentReq)
	if contentRec.Code != http.StatusOK || contentRec.Body.String() != content {
		t.Fatalf("content after replace = %d %q, want %q", contentRec.Code, contentRec.Body.String(), content)
	}
}

// Resume flow: the status endpoint reports received indices, a gap
// blocks finalizing (session kept), and a wrong declared size is
// rejected without discarding the session.
func TestAPIChunkStatusResumeGapAndSize(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	const session = "resumetest12345"
	content := strings.Repeat("resume-data-", 30)
	parts := []string{content[:120], content[120:240], content[240:]}

	postChunk := func(index int, body string) int {
		request := httptestRequest(t, http.MethodPost,
			"/admin/api/v1/assets/chunks?session="+session+"&complete=0",
			cookies, token, "multipart/form-data; boundary=tonkagoboundary",
			chunkFieldBody("chunk", "application/octet-stream", []byte(body), "index", itoa(index)))
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	finalize := func(declared int) int {
		request := httptestRequest(t, http.MethodPost,
			"/admin/api/v1/assets/chunks?session="+session+"&complete=1",
			cookies, token, "multipart/form-data; boundary=tonkagoboundary",
			twoFieldBody("filename", "big.txt", "size", itoa(declared)))
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code == http.StatusCreated {
			var asset map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &asset); err != nil {
				t.Fatalf("finalize body: %v", err)
			}
			if int(asset["size_bytes"].(float64)) != len(content) {
				t.Fatalf("size = %v, want %d", asset["size_bytes"], len(content))
			}
		}
		return recorder.Code
	}

	if code := postChunk(0, parts[0]); code != http.StatusOK {
		t.Fatalf("chunk 0 = %d, want 200", code)
	}
	if code := postChunk(2, parts[2]); code != http.StatusOK {
		t.Fatalf("chunk 2 = %d, want 200", code)
	}

	code, body := apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/assets/chunks?session="+session, "", nil)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	received, _ := apiMap(t, body)["received"].([]any)
	if len(received) != 2 || received[0] != float64(0) || received[1] != float64(2) {
		t.Fatalf("received = %v, want [0 2]", received)
	}

	// Gap at index 1: finalize is refused, the session survives.
	if code := finalize(len(content)); code != http.StatusBadRequest {
		t.Fatalf("finalize with gap = %d, want 400", code)
	}
	if code := postChunk(1, parts[1]); code != http.StatusOK {
		t.Fatalf("chunk 1 (resume) = %d, want 200", code)
	}

	// Wrong declared size: refused, session survives for a retry.
	if code := finalize(999); code != http.StatusBadRequest {
		t.Fatalf("finalize wrong size = %d, want 400", code)
	}
	if code := finalize(len(content)); code != http.StatusCreated {
		t.Fatalf("finalize = %d, want 201", code)
	}
}

// Per-chunk checksums: a wrong checksum rejects the chunk at POST
// time; the correct one is accepted and finalizes cleanly.
func TestAPIChunkChecksumMismatch(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	const session = "checksumtest123"
	content := "checksum-content"
	sum := sha256.Sum256([]byte(content))
	correct := hex.EncodeToString(sum[:])

	postWithChecksum := func(checksum string) int {
		var body strings.Builder
		body.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"index\"\r\n\r\n0\r\n")
		body.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"checksum\"\r\n\r\n" + checksum + "\r\n")
		body.WriteString("--tonkagoboundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"chunk\"\r\nContent-Type: application/octet-stream\r\n\r\n")
		body.WriteString(content)
		body.WriteString("\r\n--tonkagoboundary--\r\n")
		request := httptestRequest(t, http.MethodPost,
			"/admin/api/v1/assets/chunks?session="+session+"&complete=0",
			cookies, token, "multipart/form-data; boundary=tonkagoboundary", body.String())
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}

	if code := postWithChecksum(strings.Repeat("0", 64)); code != http.StatusBadRequest {
		t.Fatalf("wrong checksum = %d, want 400", code)
	}
	if code := postWithChecksum(correct); code != http.StatusOK {
		t.Fatalf("correct checksum = %d, want 200", code)
	}

	request := httptestRequest(t, http.MethodPost,
		"/admin/api/v1/assets/chunks?session="+session+"&complete=1",
		cookies, token, "multipart/form-data; boundary=tonkagoboundary",
		twoFieldBody("filename", "big.txt", "size", itoa(len(content))))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("finalize = %d, %s", recorder.Code, recorder.Body.String())
	}
}
