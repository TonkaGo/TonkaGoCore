package fields

import (
	"encoding/json"
	"strings"
	"testing"
)

func decodeClass(t *testing.T, raw string) ClassDefinition {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	definition, err := ParseClassDefinition(value)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return definition
}

func TestDiffDetectsRename(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"title","type":"input","required":true,"localized":true}]}`)
	new := decodeClass(t, `{"fields":[{"name":"headline","type":"input","required":true,"localized":true}]}`)
	changes := DiffClassDefinition(old, new)
	if len(changes) != 1 || changes[0].Kind != ChangeRenamed {
		t.Fatalf("changes = %+v", changes)
	}
	if changes[0].OldName != "title" || changes[0].NewName != "headline" || !changes[0].Migratable {
		t.Fatalf("rename change = %+v", changes[0])
	}
	if DataLoss(changes) {
		t.Fatal("a rename is not data loss")
	}
	operations := BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "rename" || operations[0].From != "title" || operations[0].To != "headline" {
		t.Fatalf("operations = %+v", operations)
	}
}

func TestDiffDetectsCompatibleTypeChange(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"body","type":"input"}]}`)
	new := decodeClass(t, `{"fields":[{"name":"body","type":"textarea"}]}`)
	changes := DiffClassDefinition(old, new)
	if len(changes) != 1 || changes[0].Kind != ChangeTypeChanged || !changes[0].Migratable {
		t.Fatalf("changes = %+v", changes)
	}
	operations := BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "wrap" {
		t.Fatalf("operations = %+v", operations)
	}
}

func TestDiffReportsIncompatibleTypeChange(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"count","type":"number"}]}`)
	new := decodeClass(t, `{"fields":[{"name":"count","type":"date"}]}`)
	changes := DiffClassDefinition(old, new)
	if len(changes) != 1 || changes[0].Kind != ChangeTypeChanged || changes[0].Migratable {
		t.Fatalf("changes = %+v", changes)
	}
	if !DataLoss(changes) {
		t.Fatal("an incompatible type change is data loss")
	}
	if changes[0].Reason == "" {
		t.Fatal("the change must carry a reason for the UI warning")
	}
	operations := BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "drop" {
		t.Fatalf("operations = %+v", operations)
	}
}

func TestDiffReportsRemovedField(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"teaser","type":"textarea"},{"name":"title","type":"input"}]}`)
	new := decodeClass(t, `{"fields":[{"name":"title","type":"input"}]}`)
	changes := DiffClassDefinition(old, new)
	if len(changes) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	removed, unchanged := changes[0], changes[1]
	if removed.Kind != ChangeRemoved || removed.OldName != "teaser" {
		t.Fatalf("first change = %+v", removed)
	}
	if unchanged.Kind != ChangeUnchanged || unchanged.NewName != "title" {
		t.Fatalf("second change = %+v", unchanged)
	}
	if !DataLoss(changes) {
		t.Fatal("a removed field is data loss")
	}
}

func TestDiffUnchangedAndAdded(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"title","type":"input"}]}`)
	new := decodeClass(t, `{"fields":[{"name":"title","type":"input"},{"name":"date","type":"date","required":true}]}`)
	changes := DiffClassDefinition(old, new)
	if len(changes) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
	if changes[0].Kind != ChangeUnchanged || changes[1].Kind != ChangeAdded || changes[1].NewName != "date" {
		t.Fatalf("changes = %+v", changes)
	}
	if DataLoss(changes) {
		t.Fatal("adding a field is not data loss")
	}
}

func TestSelectToMultiselectWrapsValues(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"category","type":"select","options":["A","B"]}]}`)
	new := decodeClass(t, `{"fields":[{"name":"category","type":"multiselect","options":["A","B"]}]}`)
	changes := DiffClassDefinition(old, new)
	if len(changes) != 1 || changes[0].Kind != ChangeTypeChanged || !changes[0].Migratable {
		t.Fatalf("changes = %+v", changes)
	}
	operations := BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "wrap" {
		t.Fatalf("operations = %+v", operations)
	}
}
