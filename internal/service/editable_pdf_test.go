package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

type pdfTestAssets struct {
	asset *core.Asset
	err   error
}

func (s pdfTestAssets) Get(context.Context, core.UserAccess, int64) (*core.Asset, error) {
	return s.asset, s.err
}
func (s pdfTestAssets) ListChildren(context.Context, core.UserAccess, int64) ([]core.Asset, error) {
	return nil, nil
}

func TestPDFEditableValidation(t *testing.T) {
	service := NewDocumentService(nil, nil)
	row := core.DocumentEditable{Name: "pdf", Type: core.EditableTypePDF, Data: json.RawMessage(`{"asset_id":"1"}`)}
	service.SetBrickAssets(pdfTestAssets{asset: &core.Asset{Type: core.AssetTypeDocument, MimeType: "application/pdf"}})
	if err := service.validatePDFEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); err != nil {
		t.Fatal(err)
	}
	for _, asset := range []*core.Asset{nil, {Type: core.AssetTypeImage, MimeType: "image/png"}, {Type: core.AssetTypeDocument, MimeType: "text/plain"}} {
		service.SetBrickAssets(pdfTestAssets{asset: asset})
		if err := service.validatePDFEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("asset %+v: %v", asset, err)
		}
	}
	service.SetBrickAssets(pdfTestAssets{err: core.ErrForbidden})
	if err := service.validatePDFEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("permission: %v", err)
	}
	row.Data = json.RawMessage(`{"asset_id":""}`)
	if err := service.validatePDFEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); err != nil {
		t.Fatalf("clear: %v", err)
	}
}
