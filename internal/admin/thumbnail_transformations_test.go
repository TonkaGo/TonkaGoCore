package admin_test

import (
	"net/http"
	"testing"
)

func TestThumbnailTransformationsRoundTrip(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "s3cret-password", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "pipeline_test", "width": 100, "height": 100, "mode": "focus",
		"format": "png", "quality": 82, "high_resolution": 1,
		"transformations": []any{map[string]any{"type": "scale_width", "width": 40}, map[string]any{"type": "grayscale"}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d: %v", code, body)
	}
	id, ok := apiMap(t, body)["id"].(float64)
	if !ok {
		t.Fatalf("missing ID: %v", body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/thumbnails/"+itoa(int(id)), token, map[string]any{
		"width": 200, "height": 100, "mode": "focus", "format": "png", "quality": 82, "high_resolution": 1,
	})
	if code != http.StatusOK {
		t.Fatalf("legacy update = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/thumbnails", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d: %v", code, body)
	}
	rows := body.([]any)
	for _, row := range rows {
		entry := apiMap(t, row)
		if entry["name"] == "pipeline_test" {
			steps, ok := entry["transformations"].([]any)
			if !ok || len(steps) != 2 || apiMap(t, steps[0])["type"] != "scale_width" || apiMap(t, steps[1])["type"] != "grayscale" {
				t.Fatalf("transformations not preserved: %v", entry["transformations"])
			}
			return
		}
	}
	t.Fatal("created configuration not found")
}
