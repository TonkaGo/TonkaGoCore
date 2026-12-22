package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type testBrickSettingsRegistry struct{}

func (testBrickSettingsRegistry) Type(key string) (core.BrickType, bool) {
	if key != "gallery" {
		return core.BrickType{}, false
	}
	return core.BrickType{Settings: []core.BrickField{
		{Name: "folder_id", Type: "asset_folder"},
		{Name: "color", Type: "select", Options: []core.BrickOption{{Value: "dark", Label: "Dunkel"}}},
		{Name: "thumbnail", Type: "thumbnail"},
	}}, true
}

type testBrickThumbnails struct{}

func (testBrickThumbnails) GetByName(_ context.Context, name string) (*core.ThumbnailConfig, error) {
	if name == "hero" {
		return &core.ThumbnailConfig{Name: name}, nil
	}
	return nil, nil
}

type testBrickSettingsAssets struct{}

func (testBrickSettingsAssets) Get(_ context.Context, access core.UserAccess, id int64) (*core.Asset, error) {
	if id == 2 {
		return &core.Asset{ID: id, Path: "/assets/image", Type: core.AssetTypeImage}, nil
	}
	if id != 1 {
		return nil, nil
	}
	if !access.Allows(core.ElementAsset, "/assets/folder", core.RightView) {
		return nil, core.ErrForbidden
	}
	return &core.Asset{ID: id, Path: "/assets/folder", Type: core.AssetTypeFolder}, nil
}

func (testBrickSettingsAssets) ListChildren(context.Context, core.UserAccess, int64) ([]core.Asset, error) {
	return []core.Asset{{Path: "/assets/folder/image.jpg", Type: core.AssetTypeImage}}, nil
}

func TestValidateBrickSettings(t *testing.T) {
	service := NewDocumentService(nil, nil)
	service.SetBricks(testBrickSettingsRegistry{})
	service.SetBrickAssets(testBrickSettingsAssets{})
	service.SetBrickThumbnails(testBrickThumbnails{})
	access := core.UserAccess{Workspaces: []core.WorkspaceGrant{{
		ElementType: core.ElementAsset, PathPrefix: "/assets", Rights: core.PathRights{View: true, List: true},
	}}}
	for _, tt := range []struct {
		name, data string
		access     core.UserAccess
		want       error
	}{
		{"valid", `{"folder_id":"1","color":"dark"}`, access, nil},
		{"valid thumbnail", `{"thumbnail":"hero"}`, access, nil},
		{"unknown thumbnail", `{"thumbnail":"missing"}`, access, core.ErrInvalid},
		{"empty", `{}`, access, nil},
		{"unknown select", `{"color":"other"}`, access, core.ErrInvalid},
		{"invalid ID", `{"folder_id":12}`, access, core.ErrInvalid},
		{"non-folder", `{"folder_id":"2"}`, access, core.ErrInvalid},
		{"missing folder", `{"folder_id":"3"}`, access, core.ErrInvalid},
		{"no access", `{"folder_id":"1"}`, core.UserAccess{}, core.ErrForbidden},
		{"no list", `{"folder_id":"1"}`, core.UserAccess{Workspaces: []core.WorkspaceGrant{{
			ElementType: core.ElementAsset, PathPrefix: "/assets", Rights: core.PathRights{View: true},
		}}}, core.ErrForbidden},
		{"hidden image", `{"folder_id":"1"}`, core.UserAccess{Workspaces: []core.WorkspaceGrant{
			{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/assets", Rights: core.PathRights{View: true, List: true}},
			{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/assets/folder/image.jpg", Rights: core.PathRights{}},
		}}, core.ErrForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw := fmt.Sprintf(`{"bricks":[{"type":"gallery","data":%s}]}`, tt.data)
			editables := []core.DocumentEditable{{Name: "areas:content", Type: "block", Data: json.RawMessage(raw)}}
			err := service.validateBrickSettings(context.Background(), tt.access, editables)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}
