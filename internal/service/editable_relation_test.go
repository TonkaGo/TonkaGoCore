package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

type relationTestObjects struct {
	object *core.Object
	err    error
}

func (s relationTestObjects) Get(context.Context, core.UserAccess, int64) (*core.Object, error) {
	return s.object, s.err
}

func TestRelationEditableValidation(t *testing.T) {
	service := NewDocumentService(nil, nil)
	row := core.DocumentEditable{Name: "relation", Type: core.EditableTypeRelation, Data: json.RawMessage(`{"value":{"type":"object","id":1}}`)}
	classID := int64(1)
	service.SetRelationObjects(relationTestObjects{object: &core.Object{Type: core.ObjectTypeObject, ClassID: &classID}})
	if err := service.validateRelationEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); err != nil {
		t.Fatal(err)
	}
	service.SetRelationObjects(relationTestObjects{err: core.ErrForbidden})
	if err := service.validateRelationEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("permission: %v", err)
	}
	service.SetRelationObjects(relationTestObjects{object: &core.Object{Type: core.ObjectTypeFolder}})
	if err := service.validateRelationEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("folder: %v", err)
	}
	row.Data = json.RawMessage(`{"value":{"type":"asset","id":1}}`)
	service.SetBrickAssets(pdfTestAssets{asset: &core.Asset{Type: core.AssetTypeFolder}})
	if err := service.validateRelationEditables(context.Background(), core.UserAccess{}, []core.DocumentEditable{row}); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("asset folder: %v", err)
	}
}
