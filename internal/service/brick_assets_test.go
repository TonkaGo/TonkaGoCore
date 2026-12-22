package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestValidateBrickAssetField(t *testing.T) {
	service := NewDocumentService(nil, nil)
	service.SetBrickAssets(testBrickSettingsAssets{})
	admin := core.UserAccess{IsAdmin: true}
	for _, tt := range []struct {
		name    string
		field   core.BrickField
		value   string
		wantErr error
	}{
		{"scalar image", core.BrickField{Name: "photo", Type: "asset", AllowedAssetTypes: []string{"image"}}, `"2"`, nil},
		{"nested image", core.BrickField{Name: "photo", Type: "asset", AllowedAssetTypes: []string{"image"}}, `{"asset_id":"2","caption":"text"}`, nil},
		{"multiple", core.BrickField{Name: "images", Type: "assetlist", AllowedAssetTypes: []string{"image", "video"}}, `["2",2]`, nil},
		{"legacy csv", core.BrickField{Name: "images", Type: "assetlist"}, `"2, 2"`, nil},
		{"folder", core.BrickField{Name: "photo", Type: "asset"}, `"1"`, core.ErrInvalid},
		{"wrong subtype", core.BrickField{Name: "photo", Type: "asset", AllowedAssetTypes: []string{"video"}}, `"2"`, core.ErrInvalid},
		{"missing", core.BrickField{Name: "photo", Type: "asset"}, `"99"`, nil}, // deleted assets degrade like flat editables instead of blocking saves
		{"invalid list", core.BrickField{Name: "images", Type: "assetlist"}, `{"asset_id":"2"}`, core.ErrInvalid},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := service.validateBrickAssetField(context.Background(), admin, tt.field, json.RawMessage(tt.value))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("validation = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
