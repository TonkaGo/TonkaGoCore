package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type testReferenceAssets struct{}

// Asset 7 lives under /private, asset 8 under /public.
func (testReferenceAssets) Get(_ context.Context, access core.UserAccess, id int64) (*core.Asset, error) {
	path := map[int64]string{7: "/private/secret.pdf", 8: "/public/photo.jpg"}[id]
	if path == "" {
		return nil, nil
	}
	if !access.Allows(core.ElementAsset, path, core.RightView) {
		return nil, core.ErrForbidden
	}
	return &core.Asset{ID: id, Path: path, Type: core.AssetTypeImage}, nil
}

func (testReferenceAssets) ListChildren(context.Context, core.UserAccess, int64) ([]core.Asset, error) {
	return nil, nil
}

func TestValidateAssetReferences(t *testing.T) {
	service := NewDocumentService(nil, nil)
	service.SetBrickAssets(testReferenceAssets{})
	access := core.UserAccess{Workspaces: []core.WorkspaceGrant{{
		ElementType: core.ElementAsset, PathPrefix: "/public", Rights: core.PathRights{View: true, List: true},
	}}}
	for _, tt := range []struct {
		name, editableType, data string
		want                     error
	}{
		{"visible gallery", "core/gallery", `{"asset_ids":[8]}`, nil},
		{"hidden gallery", "core/gallery", `{"asset_ids":[8,7]}`, core.ErrForbidden},
		{"hidden link", "core/link", `{"href":"asset:7","text":"Download"}`, core.ErrForbidden},
		{"hidden rich text", "core/wysiwyg", `{"value":"<p><a data-ref=\"asset:7\" href=\"/asset/7\">x</a></p>"}`, core.ErrForbidden},
		{"hidden nested brick", "block", `{"bricks":[{"type":"teaser","data":"{\"image\":{\"asset_id\":7}}"}]}`, core.ErrForbidden},
		{"hidden gallery folder", "core/gallery", `{"asset_ids":[],"folder_id":"7"}`, core.ErrForbidden},
		{"deleted asset", "core/gallery", `{"asset_ids":[99]}`, nil},
		{"visible link", "core/link", `{"href":"asset:8"}`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			editables := []core.DocumentEditable{{Name: "field", Type: tt.editableType, Data: json.RawMessage(tt.data)}}
			err := service.validateAssetReferences(context.Background(), access, 0, editables)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}
