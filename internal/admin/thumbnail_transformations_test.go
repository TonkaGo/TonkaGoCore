package admin_test

import (
	"net/http"
	"testing"
)

func TestThumbnailTransformationsRoundTrip(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "pipeline_test", "group": "Website", "description": "Für Seitenbilder", "width": 100, "height": 100, "mode": "focus",
		"format": "png", "quality": 82, "high_resolution": 1,
		"transformations": []any{map[string]any{"type": "scale_width", "width": 40}, map[string]any{"type": "grayscale"}},
		"responsive": []any{map[string]any{
			"media": "(max-width: 600px)", "width": 50, "height": 50,
			"options": map[string]any{
				"mode": "fit", "format": "webp", "quality": 74, "high_resolution": 2,
				"transformations": []any{map[string]any{"type": "grayscale"}},
				"preserve_color":  false, "preserve_animation": false,
			},
		}},
		"preserve_color": true, "preserve_metadata": true, "use_cropbox": true,
		"preserve_animation": false, "downloadable": true,
		"rasterize_svg": true,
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
			if entry["group"] != "Website" || entry["description"] != "Für Seitenbilder" {
				t.Fatalf("metadata not preserved by legacy update: %v", entry)
			}
			if entry["pipeline_only"] != false {
				t.Fatalf("legacy config unexpectedly changed to pipeline-only: %v", entry["pipeline_only"])
			}
			steps, ok := entry["transformations"].([]any)
			if !ok || len(steps) != 2 || apiMap(t, steps[0])["type"] != "scale_width" || apiMap(t, steps[1])["type"] != "grayscale" {
				t.Fatalf("transformations not preserved: %v", entry["transformations"])
			}
			variants, ok := entry["responsive"].([]any)
			if !ok || len(variants) != 1 || apiMap(t, variants[0])["media"] != "(max-width: 600px)" {
				t.Fatalf("responsive variants not preserved: %v", entry["responsive"])
			}
			options := apiMap(t, apiMap(t, variants[0])["options"])
			if options["mode"] != "fit" || options["format"] != "webp" ||
				options["quality"] != float64(74) || options["high_resolution"] != float64(2) ||
				options["preserve_color"] != false || options["preserve_animation"] != false {
				t.Fatalf("responsive options not preserved: %v", options)
			}
			variantTransforms, ok := options["transformations"].([]any)
			if !ok || len(variantTransforms) != 1 || apiMap(t, variantTransforms[0])["type"] != "grayscale" {
				t.Fatalf("responsive transformations not preserved: %v", options["transformations"])
			}
			for key, expected := range map[string]bool{
				"preserve_color": true, "preserve_metadata": true, "use_cropbox": true,
				"preserve_animation": false, "downloadable": true, "rasterize_svg": true,
			} {
				if entry[key] != expected {
					t.Fatalf("%s = %v; want %v", key, entry[key], expected)
				}
			}
			return
		}
	}
	t.Fatal("created configuration not found")
}

func TestThumbnailMetadataCanBeCleared(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "metadata_test", "group": "Web", "description": "Alt",
		"width": 100, "height": 100, "mode": "fit", "format": "png", "quality": 82,
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d: %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/thumbnails/"+itoa(id), token, map[string]any{
		"group": "", "description": "Neu", "width": 100, "height": 100, "mode": "fit", "format": "png", "quality": 82,
	})
	if code != http.StatusOK {
		t.Fatalf("update = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/thumbnails", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d: %v", code, body)
	}
	for _, row := range body.([]any) {
		entry := apiMap(t, row)
		if entry["name"] == "metadata_test" {
			if entry["group"] != "" || entry["description"] != "Neu" {
				t.Fatalf("metadata = %v", entry)
			}
			return
		}
	}
	t.Fatal("created configuration not found")
}

func TestThumbnailPipelineModeSurvivesLegacyUpdate(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "pipeline_only", "width": 100, "height": 100, "mode": "fit",
		"format": "png", "quality": 85, "pipeline_only": true, "transformations": []any{},
	})
	if code != http.StatusCreated {
		t.Fatalf("create = %d: %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookies, http.MethodPut, "/admin/api/v1/thumbnails/"+itoa(id), token, map[string]any{
		"width": 100, "height": 100, "mode": "fit", "format": "png", "quality": 85,
	})
	if code != http.StatusOK {
		t.Fatalf("legacy update = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookies, http.MethodGet, "/admin/api/v1/thumbnails", "", nil)
	if code != http.StatusOK {
		t.Fatalf("list = %d: %v", code, body)
	}
	for _, row := range body.([]any) {
		entry := apiMap(t, row)
		if entry["name"] == "pipeline_only" {
			if entry["pipeline_only"] != true {
				t.Fatalf("legacy update changed pipeline mode: %v", entry)
			}
			return
		}
	}
	t.Fatal("created configuration not found")
}

func TestThumbnailRejectsInvalidResponsiveOverrides(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "invalid_responsive_options", "width": 100, "height": 100, "mode": "focus",
		"format": "png", "quality": 82, "high_resolution": 1,
		"responsive": []any{map[string]any{
			"media": "(max-width: 600px)", "width": 50, "height": 50,
			"options": map[string]any{"format": "unsupported"},
		}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid responsive option status = %d, want %d", code, http.StatusBadRequest)
	}
}

func TestThumbnailRejectsDuplicateResponsiveMediaQueries(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "duplicate_responsive", "width": 100, "height": 100, "mode": "focus",
		"format": "png", "quality": 82, "high_resolution": 1,
		"responsive": []any{
			map[string]any{"media": "(max-width: 600px)", "width": 50, "height": 50},
			map[string]any{"media": "(max-width: 600px)", "width": 40, "height": 40},
		},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("duplicate responsive media query status = %d, want %d", code, http.StatusBadRequest)
	}
}

func TestThumbnailRejectsUnsafeResponsiveMediaQuery(t *testing.T) {
	handler, auth, db := testHandler(t)
	if _, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true); err != nil {
		t.Fatal(err)
	}
	cookies, token := loggedInAPISession(t, handler)
	code, _ := apiRequest(t, handler, cookies, http.MethodPost, "/admin/api/v1/thumbnails", token, map[string]any{
		"name": "invalid_responsive", "width": 100, "height": 100, "mode": "focus",
		"format": "png", "quality": 82, "high_resolution": 1,
		"responsive": []any{map[string]any{"media": `"><script>`, "width": 50, "height": 50}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("unsafe media query status = %d, want %d", code, http.StatusBadRequest)
	}
}
