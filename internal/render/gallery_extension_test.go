package render

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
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
	if gallery, ok := registry.Type("gallery"); !ok || len(gallery.Settings) != 4 {
		t.Fatalf("gallery settings not loaded: %+v", gallery)
	}
	area := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "gallery", "data": map[string]any{"folder_id": "10", "columns": "4", "asset_ids": []any{"99"}}},
	}})
	view := NewDocumentView(context.Background(), []core.DocumentEditable{area}, registry, nil, func(id, _ string) string { return "/asset/" + id }, false, nil)
	view.SetLanguageSupport(LanguageSupport{Language: "de", DefaultLanguage: "de"})
	view.SetTranslationRecorder(func(context.Context, string, string, string) error { return nil })
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id, Type: core.AssetTypeImage}, nil
	})
	view.SetAssetFolderImages(func(_ context.Context, id int64) ([]int64, error) {
		if id != 10 {
			t.Fatalf("folder = %d", id)
		}
		return []int64{12}, nil
	})
	output, err := view.area("content")
	if err != nil || !strings.Contains(string(output), `/asset/12`) || strings.Contains(string(output), `/asset/99`) || !strings.Contains(string(output), `tonkago-gallery--cols-4`) {
		t.Fatalf("gallery output = %q, %v", output, err)
	}
	view.SetAssetFolderImages(func(context.Context, int64) ([]int64, error) { return nil, nil })
	output, err = view.area("content")
	if err != nil || strings.Contains(string(output), "tonkago-gallery") || strings.Contains(string(output), `/asset/99`) {
		t.Fatalf("empty folder output = %q, %v", output, err)
	}
	area = row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "gallery", "data": map[string]any{"asset_ids": []any{"99"}}},
	}})
	view.editables[area.Name] = area
	output, err = view.area("content")
	if err != nil || !strings.Contains(string(output), `/asset/99`) || !strings.Contains(string(output), "tonkago-gallery--cols-3") {
		t.Fatalf("existing gallery output = %q, %v", output, err)
	}
}
