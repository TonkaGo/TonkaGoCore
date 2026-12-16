package admin_test

// WYSIWYG sanitizing: script, event handler and unsafe URL content
// never reach the stored draft (save path, editor-style rich text).

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAPIWysiwygSanitizing(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	cookies, token := loggedInAPISession(t, handler)

	code, created := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/documents", token, map[string]any{"parent_id": 1, 
		"site_id": 1, "key": "wysiwyg-doc", "type": "document",
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d, %v", code, created)
	}
	documentID := int(apiMap(t, created)["id"].(float64))
	idPath := "/admin/api/v1/documents/" + itoa(documentID)

	// A flat wysiwyg editable with hostile content plus a richtext brick
	// field inside the content area; publish makes the live state the
	// read target (the draft path applies the same sanitizer).
	code, published := apiRequest(t, handler, cookies, http.MethodPost, idPath+"/publish", token, map[string]any{
		"editables": []map[string]any{
			{"name": "intro", "type": "wysiwyg", "data": map[string]any{
				"text": `<p onclick="x()">Text</p><script>alert(1)</script><a href="javascript:evil()">b</a><b>bold</b>`,
			}},
			{"name": "areas:content", "type": "block", "data": map[string]any{
				"bricks": []map[string]any{
					{"id": "b1", "type": "richtext", "data": map[string]any{
						"text": `<img src="data:text/html,x" onerror="evil()">pict`,
					}},
				},
			}},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("publish = %d, %v", code, published)
	}

	// The stored state is clean: script gone, handlers gone, unsafe
	// URLs gone, safe markup intact.
	code, detail := apiRequest(t, handler, cookies, http.MethodGet, idPath, "", nil)
	if code != http.StatusOK {
		t.Fatalf("detail = %d", code)
	}
	editables := apiMap(t, detail)["editables"].([]any)
	var intro, brickPayload string
	for _, editable := range editables {
		row := apiMap(t, editable)
		name, _ := row["name"].(string)
		payload, _ := row["data"].(map[string]any)
		if name == "intro" {
			intro, _ = payload["text"].(string)
		}
		if name == "areas:content" {
			brickPayload = prettyJSON(t, payload)
		}
	}
	if intro != `<p>Text</p><a>b</a><b>bold</b>` {
		t.Fatalf("flat wysiwyg stored = %q", intro)
	}
	if strings.Contains(brickPayload, "onerror") || strings.Contains(brickPayload, "data:") {
		t.Fatalf("brick wysiwyg stored = %q", brickPayload)
	}
	if !strings.Contains(brickPayload, "pict") {
		t.Fatalf("brick text lost = %q", brickPayload)
	}
}

// prettyJSON encodes a payload for the containment assertions.
func prettyJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(encoded)
}
