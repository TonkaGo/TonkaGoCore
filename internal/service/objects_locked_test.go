package service

import (
	"context"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

func TestProtectLockedFields(t *testing.T) {
	class := fields.ClassDefinition{Fields: []fields.FieldDefinition{
		{Name: "title", FieldType: fields.FieldInput},
		{Name: "sku", FieldType: fields.FieldInput, Locked: true},
		{Name: "confirmed", FieldType: fields.FieldNewsletterConfirmed},
	}}
	stored := map[string]any{"title": "a", "sku": "X1", "confirmed": true}
	editor := core.UserAccess{}
	admin := core.UserAccess{GlobalPermissions: map[string]bool{PermissionObjectsAdminMode: true}}

	// Code writes (no studio mark) are never restricted.
	if err := protectLockedFields(context.Background(), editor, class, stored, map[string]any{"sku": "Z"}); err != nil {
		t.Fatalf("code write refused: %v", err)
	}
	studio := WithStudioWrite(context.Background(), false)
	data := map[string]any{"title": "b"}
	if err := protectLockedFields(studio, editor, class, stored, data); err != nil || data["sku"] != "X1" || data["confirmed"] != true {
		t.Fatalf("missing locked fields must be restored: %v %v", err, data)
	}
	if err := protectLockedFields(studio, editor, class, stored, map[string]any{"sku": "X1", "confirmed": true}); err != nil {
		t.Fatalf("unchanged locked values refused: %v", err)
	}
	if err := protectLockedFields(studio, editor, class, stored, map[string]any{"sku": "Z"}); err == nil {
		t.Fatal("changed locked field accepted")
	}
	if err := protectLockedFields(studio, editor, class, stored, map[string]any{"confirmed": false}); err == nil {
		t.Fatal("newsletterconfirmed must be locked implicitly")
	}
	if err := protectLockedFields(studio, editor, class, nil, map[string]any{"sku": "new"}); err == nil {
		t.Fatal("locked field set on creation")
	}
	// Admin mode needs the header AND the permission.
	mode := WithStudioWrite(context.Background(), true)
	if err := protectLockedFields(mode, editor, class, stored, map[string]any{"sku": "Z"}); err == nil {
		t.Fatal("admin mode without permission accepted")
	}
	if err := protectLockedFields(studio, admin, class, stored, map[string]any{"sku": "Z"}); err == nil {
		t.Fatal("permission without admin mode accepted")
	}
	if err := protectLockedFields(mode, admin, class, stored, map[string]any{"sku": "Z"}); err != nil {
		t.Fatalf("admin mode refused: %v", err)
	}
}
