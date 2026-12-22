package render

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func TestZZSliderBrickRender(t *testing.T) {
	dir := os.Getenv("TONKAGO_TEST_BRICKS_DIR")
	if dir == "" {
		t.Skip("TONKAGO_TEST_BRICKS_DIR not set")
	}
	registry, err := editables.LoadAreaBricks(dir)
	if err != nil {
		t.Fatal(err)
	}
	slider, ok := registry.Type("slider")
	if !ok {
		t.Fatal("slider brick not loaded")
	}
	t.Logf("slider settings: %+v", slider.Settings)
	area := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "slider", "data": map[string]any{"folder_id": "15", "asset_ids": []any{json.Number("16")}}},
	}})
	view := NewDocumentView(context.Background(), []core.DocumentEditable{area}, registry, nil, func(id, _ string) string { return "/asset/" + id }, false, nil)
	view.SetLanguageSupport(LanguageSupport{Language: "de", DefaultLanguage: "de"})
	view.SetTranslationRecorder(func(context.Context, string, string, string) error { return nil })
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id, Type: core.AssetTypeImage}, nil
	})
	view.SetAssetFolderImages(func(_ context.Context, id int64) ([]int64, error) {
		if id != 15 {
			t.Fatalf("folder id = %d", id)
		}
		return []int64{16, 17}, nil
	})
	output, err := view.area("content")
	if err != nil {
		t.Fatalf("area err: %v output=%q", err, output)
	}
	if !strings.Contains(string(output), "tonkago-slider") {
		t.Fatalf("slider output missing: %q", output)
	}
}
