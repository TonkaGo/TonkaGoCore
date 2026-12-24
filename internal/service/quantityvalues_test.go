package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

type fakeQuantityStore struct {
	units map[string]store.QuantityValue
}

func (f *fakeQuantityStore) List(_ context.Context) ([]store.QuantityValue, error) {
	out := make([]store.QuantityValue, 0, len(f.units))
	for _, unit := range f.units {
		out = append(out, unit)
	}
	return out, nil
}

func (f *fakeQuantityStore) Get(_ context.Context, id string) (*store.QuantityValue, error) {
	if unit, ok := f.units[id]; ok {
		return &unit, nil
	}
	return nil, nil
}

func (f *fakeQuantityStore) Create(_ context.Context, unit store.QuantityValue) (store.QuantityValue, error) {
	if _, exists := f.units[unit.ID]; exists {
		return store.QuantityValue{}, core.ErrConflict
	}
	f.units[unit.ID] = unit
	return unit, nil
}

func (f *fakeQuantityStore) Update(_ context.Context, unit store.QuantityValue) (store.QuantityValue, error) {
	if _, exists := f.units[unit.ID]; !exists {
		return store.QuantityValue{}, core.ErrNotFound
	}
	f.units[unit.ID] = unit
	return unit, nil
}

func (f *fakeQuantityStore) Delete(_ context.Context, id string) error {
	if _, exists := f.units[id]; !exists {
		return core.ErrNotFound
	}
	delete(f.units, id)
	return nil
}

func TestQuantityValueServiceConvertAndCSV(t *testing.T) {
	svc := NewQuantityValueService(&fakeQuantityStore{units: map[string]store.QuantityValue{}})
	access := core.UserAccess{GlobalPermissions: map[string]bool{PermissionClassesManage: true}}
	ctx := context.Background()

	if _, err := svc.Create(ctx, access, store.QuantityValue{
		ID: "Gramm", Abbreviation: "g", Name: "Gramm", BaseUnit: "kg", Factor: 0.001,
	}); err != nil {
		t.Fatalf("create gramm: %v", err)
	}
	if _, err := svc.Create(ctx, access, store.QuantityValue{
		ID: "kilogramm", Abbreviation: "kg", Name: "Kilogramm", BaseUnit: "kg", Factor: 1,
	}); err != nil {
		t.Fatalf("create kg: %v", err)
	}

	base, unit, err := svc.ConvertToBase(ctx, "g", 2500)
	if err != nil || base != 2.5 || unit != "kg" {
		t.Fatalf("convert g = %v %q %v, want 2.5 kg", base, unit, err)
	}
	if _, _, err := svc.ConvertToBase(ctx, "unknown", 1); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown unit err = %v, want ErrNotFound", err)
	}

	exported, err := svc.ExportCSV(ctx, access)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(exported, "gramm;g;Gramm;kg;0.001;0;") {
		t.Fatalf("export = %q", exported)
	}

	// Import upserts: existing gramm gets a new factor, liter is new.
	count, err := svc.ImportCSV(ctx, access, "id;abbreviation;name;base_unit;factor;offset;converter\n"+
		"gramm;g;Gramm;kg;0.001;0;\n"+
		"liter;l;Liter;ml;1000;0;\n")
	if err != nil || count != 2 {
		t.Fatalf("import = %d, %v", count, err)
	}
	ml, unit, err := svc.ConvertToBase(ctx, "liter", 2)
	if err != nil || ml != 2000 || unit != "ml" {
		t.Fatalf("convert l = %v %q %v, want 2000 ml", ml, unit, err)
	}

	// Zero factor and blank abbreviation are refused.
	if _, err := svc.Create(ctx, access, store.QuantityValue{ID: "bad", Abbreviation: "x", Factor: 0}); err == nil {
		t.Fatal("zero factor must be refused")
	}
	if _, err := svc.Create(ctx, access, store.QuantityValue{ID: "bad2", Abbreviation: "", Factor: 1}); err == nil {
		t.Fatal("blank abbreviation must be refused")
	}
	// Permission guard.
	if _, err := svc.List(ctx, core.UserAccess{}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("no-permission err = %v, want ErrForbidden", err)
	}
}
