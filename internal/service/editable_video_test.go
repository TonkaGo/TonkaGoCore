package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

type videoTestAssets struct {
	asset  *core.Asset
	err    error
	access core.UserAccess
	id     int64
	calls  int
}

func (s *videoTestAssets) Get(_ context.Context, access core.UserAccess, id int64) (*core.Asset, error) {
	s.access = access
	s.id = id
	s.calls++
	return s.asset, s.err
}

func (*videoTestAssets) ListChildren(context.Context, core.UserAccess, int64) ([]core.Asset, error) {
	return nil, nil
}

func TestVideoEditableValidation(t *testing.T) {
	access := core.UserAccess{UserID: 17}
	service := NewDocumentService(nil, nil)
	row := core.DocumentEditable{Name: "movie", Type: core.EditableTypeVideo, Data: json.RawMessage(`{"asset_id":"42"}`)}
	lookup := &videoTestAssets{asset: &core.Asset{ID: 42, Type: core.AssetTypeVideo, MimeType: "video/webm"}}
	service.SetBrickAssets(lookup)
	if err := service.validateVideoEditables(context.Background(), access, []core.DocumentEditable{row}); err != nil {
		t.Fatal(err)
	}
	if lookup.calls != 1 || lookup.id != 42 || lookup.access.UserID != access.UserID {
		t.Fatalf("asset lookup did not preserve ID/access: %+v", lookup)
	}

	for _, asset := range []*core.Asset{
		nil,
		{Type: core.AssetTypeImage, MimeType: "video/mp4"},
		{Type: core.AssetTypeVideo, MimeType: "application/octet-stream"},
		{Type: core.AssetTypeVideo, MimeType: "video/"},
		{Type: core.AssetTypeVideo, MimeType: "video/mp4 invalid"},
	} {
		service.SetBrickAssets(&videoTestAssets{asset: asset})
		if err := service.validateVideoEditables(context.Background(), access, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("asset %+v: %v", asset, err)
		}
	}
	service.SetBrickAssets(&videoTestAssets{asset: &core.Asset{Type: core.AssetTypeVideo, MimeType: "VIDEO/webm; codecs=vp9"}})
	if err := service.validateVideoEditables(context.Background(), access, []core.DocumentEditable{row}); err != nil {
		t.Fatalf("video MIME with parameters: %v", err)
	}

	service.SetBrickAssets(&videoTestAssets{err: core.ErrForbidden})
	if err := service.validateVideoEditables(context.Background(), access, []core.DocumentEditable{row}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("view authorization error: %v", err)
	}
	row.Data = json.RawMessage(`{"asset_id":""}`)
	service.SetBrickAssets(nil)
	if err := service.validateVideoEditables(context.Background(), access, []core.DocumentEditable{row}); err != nil {
		t.Fatalf("cleared value: %v", err)
	}
}

func TestVideoEditableValidationRejectsMalformedValue(t *testing.T) {
	service := NewDocumentService(nil, nil)
	row := core.DocumentEditable{Name: "movie", Type: core.EditableTypeVideo, Data: json.RawMessage(`{"asset_id":"../remote"}`)}
	if err := service.validateVideoEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("invalid value: %v", err)
	}
}
