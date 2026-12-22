package render

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestTemplateAssetChildrenAndDescendants(t *testing.T) {
	view := testView(t, nil, false)
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id, Type: core.AssetTypeImage}, nil
	})
	view.SetAssetFolderAssets(func(_ context.Context, id int64, recursive bool, kind string) ([]core.Asset, error) {
		if id != 4 || kind != "image" {
			t.Fatalf("folder = %d, kind = %s", id, kind)
		}
		assets := []core.Asset{{ID: 8, Type: core.AssetTypeImage, Metadata: []byte(`{"alt":{"de":"Ein Bild"},"title":"Titel"}`)}}
		if recursive {
			assets = append(assets, core.Asset{ID: 9, Type: core.AssetTypeImage})
		}
		return assets, nil
	})
	children, err := view.assetChildren("4", "image")
	if err != nil || len(children) != 1 || !children[0].IsImage() || children[0].Alt != "Ein Bild" || children[0].Title != "Titel" {
		t.Fatalf("children = %+v, %v", children, err)
	}
	descendants, err := view.assetDescendants(4, "image")
	if err != nil || len(descendants) != 2 || descendants[1].ID != 9 {
		t.Fatalf("descendants = %+v, %v", descendants, err)
	}
	thumbnail, err := view.thumbnail(descendants[0].ID, "thumb")
	if err != nil || !strings.Contains(thumbnail.URL, "/thumb/thumb/8") {
		t.Fatalf("thumbnail = %+v, %v", thumbnail, err)
	}
	if _, err := view.assetDescendants(true); err == nil {
		t.Fatal("invalid folder accepted")
	}
	expected := errors.New("lookup failed")
	view.SetAssetFolderAssets(func(context.Context, int64, bool, string) ([]core.Asset, error) { return nil, expected })
	if _, err := view.assetChildren(4); !errors.Is(err, expected) {
		t.Fatalf("folder error = %v", err)
	}
}
