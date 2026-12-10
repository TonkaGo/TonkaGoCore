package render

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/editables"
)

func TestGalleryExtensionSettings(t *testing.T) {
	dir := os.Getenv("TONKAGO_TEST_BRICKS_DIR")
	if dir == "" {
		t.Skip("TONKAGO_TEST_BRICKS_DIR not set")
	}
	registry, err := editables.LoadAreaBricks(dir)
	if err != nil {
		t.Fatal(err)
	}
	if gallery, ok := registry.Type("gallery"); !ok || len(gallery.Settings) != 3 {
		t.Fatalf("gallery settings not loaded: %+v", gallery)
	}
	area := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "gallery", "data": map[string]any{"folder_id": "10", "color": "dark", "asset_ids": []any{"99"}}},
	}})
	view := NewDocumentView(context.Background(), []core.DocumentEditable{area}, registry, nil, func(id, _ string) string { return "/asset/" + id }, false, nil)
	view.SetLanguageSupport(LanguageSupport{Language: "de", DefaultLanguage: "de"})
	view.SetTranslationRecorder(func(context.Context, string, string, string) error { return nil })
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id, Type: core.AssetTypeImage}, nil
	})
	view.SetAssetFolderAssets(func(_ context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
		if id != 10 || !recursive || kind != core.AssetTypeImage {
			t.Fatalf("folder = %d, recursive = %v, kind = %s", id, recursive, kind)
		}
		return []core.Asset{{ID: 12, Type: core.AssetTypeImage}}, nil
	})
	output, err := view.area("content")
	if err != nil || !strings.Contains(string(output), `/asset/12`) || strings.Contains(string(output), `/asset/99`) || !strings.Contains(string(output), `background:#252525`) {
		t.Fatalf("gallery output = %q, %v", output, err)
	}
	view.SetAssetFolderAssets(func(context.Context, int64, bool, string) ([]core.Asset, error) { return nil, nil })
	output, err = view.area("content")
	if err != nil || !strings.Contains(string(output), "Keine Bilder gewählt") || strings.Contains(string(output), `/asset/99`) {
		t.Fatalf("empty folder output = %q, %v", output, err)
	}
	area = row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "gallery", "data": map[string]any{"asset_ids": []any{"99"}}},
	}})
	view.editables[area.Name] = area
	output, err = view.area("content")
	if err != nil || !strings.Contains(string(output), `/asset/99`) {
		t.Fatalf("existing gallery output = %q, %v", output, err)
	}
}
