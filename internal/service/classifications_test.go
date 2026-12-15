package service_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
)

func TestClassificationStoreAssignsFieldsToClass(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	classifications := service.NewClassificationService(store.NewClassifications(f.db.Queries()), f.classes)

	if _, err := classifications.CreateGroup(ctx, noAccess(), "productdata", "Produktdaten", ""); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("create group without permission = %v, want forbidden", err)
	}
	group, err := classifications.CreateGroup(ctx, adminAccess(), "productdata", "Produktdaten", "Technische Daten")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := classifications.CreateKey(ctx, adminAccess(), group.ID, "weight", "Gewicht", core.ClassificationNumber, nil, "kg", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := classifications.CreateKey(ctx, adminAccess(), group.ID, "color", "Farbe", core.ClassificationSelect, []string{"rot", "blau"}, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := classifications.CreateKey(ctx, adminAccess(), group.ID, "badselect", "Defekt", core.ClassificationSelect, nil, "", ""); err == nil {
		t.Fatal("select key without options must fail")
	}

	class := mustClass(t, f, "CsProduct", `{"fields":[{"name":"title","type":"input"}]}`)
	updated, err := classifications.AssignToClass(ctx, adminAccess(), group.ID, class.ID)
	if err != nil {
		t.Fatal(err)
	}
	definition := string(updated.Definition)
	if !strings.Contains(definition, "cs_productdata_weight") || !strings.Contains(definition, "cs_productdata_color") {
		t.Fatalf("assigned definition missing classification fields: %s", definition)
	}
	if _, err := classifications.AssignToClass(ctx, adminAccess(), group.ID, class.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second assign = %v, want conflict", err)
	}

	// The materialized fields validate like native fields.
	mustCreateObject(t, f, "cs-widget", "CsProduct", `{"title":"Widget","cs_productdata_weight":2.5,"cs_productdata_color":"rot"}`)
	if _, err := f.objects.CreateObject(ctx, adminAccess(), f.userID, nil, "cs-bad", "CsProduct", map[string]any{"cs_productdata_color": "grün"}, 0); err == nil {
		t.Fatal("invalid select value for classification field must fail")
	}

	unassigned, err := classifications.UnassignFromClass(ctx, adminAccess(), group.ID, class.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unassigned.Definition), "cs_productdata") {
		t.Fatalf("unassign left classification fields behind: %s", unassigned.Definition)
	}
}
