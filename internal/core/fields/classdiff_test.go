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

func TestAssetRelationConversionsWarnAboutIncompatibleValues(t *testing.T) {
	for _, pair := range [][2]string{
		{"asset", "relation"}, {"relation", "asset"},
		{"assets", "relations"}, {"relations", "assets"},
	} {
		t.Run(pair[0]+"_to_"+pair[1], func(t *testing.T) {
			old := decodeClass(t, `{"fields":[{"name":"link","type":"`+pair[0]+`"}]}`)
			next := decodeClass(t, `{"fields":[{"name":"link","type":"`+pair[1]+`"}]}`)
			changes := DiffClassDefinition(old, next)
			if len(changes) != 1 || changes[0].Migratable || !DataLoss(changes) {
				t.Fatalf("conversion must warn about data loss: %+v", changes)
			}
		})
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

func TestTextToWysiwygEscapesHTML(t *testing.T) {
	for _, oldType := range []string{"input", "textarea"} {
		old := decodeClass(t, `{"fields":[{"name":"body","type":"`+oldType+`"}]}`)
		new := decodeClass(t, `{"fields":[{"name":"body","type":"wysiwyg"}]}`)
		changes := DiffClassDefinition(old, new)
		if len(changes) != 1 || changes[0].Kind != ChangeTypeChanged {
			t.Fatalf("%s: changes = %+v", oldType, changes)
		}
		if !changes[0].Migratable {
			continue
		}
		operations := BuildMigrationOperations(changes)
		if len(operations) != 1 || operations[0].Kind != "escape_html" || operations[0].From != "body" {
			t.Fatalf("%s: operations = %+v", oldType, operations)
		}
	}
}

func TestLocalizationChangeBuildsSafeMigrationAndWarnsOnFlatten(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"title","type":"input"}]}`)
	localized := decodeClass(t, `{"fields":[{"name":"title","type":"input"}],"layout":[{"type":"localizedfields","children":[{"type":"field","field":"title"}]}]}`)
	changes := DiffClassDefinition(old, localized)
	if len(changes) != 1 || changes[0].Kind != ChangeLocalizedChanged || !changes[0].Migratable {
		t.Fatalf("localization changes = %+v", changes)
	}

	if DataLoss(changes) {
		t.Fatal("localizing a scalar field should preserve its value")
	}
	operations := BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "localize" || operations[0].From != "title" {
		t.Fatalf("localization operations = %+v", operations)
	}

	flattened := decodeClass(t, `{"fields":[{"name":"title","type":"input"}],"layout":[{"type":"field","field":"title"}]}`)
	changes = DiffClassDefinition(localized, flattened)
	if len(changes) != 1 || changes[0].Kind != ChangeLocalizedChanged || changes[0].Migratable {
		t.Fatalf("flatten changes = %+v", changes)
	}
	if !DataLoss(changes) || changes[0].Reason == "" {
		t.Fatalf("flattening should warn about discarded translations: %+v", changes)
	}
	operations = BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "unlocalize" {
		t.Fatalf("flatten operations = %+v", operations)
	}
}

func TestLocalizedSelectConversionWrapsEachLanguageValue(t *testing.T) {
	old := decodeClass(t, `{"fields":[{"name":"category","type":"select","options":["A","B"],"localized":true}]}`)
	new := decodeClass(t, `{"fields":[{"name":"category","type":"multiselect","options":["A","B"],"localized":true}]}`)
	changes := DiffClassDefinition(old, new)
	operations := BuildMigrationOperations(changes)
	if len(operations) != 1 || operations[0].Kind != "wrap_localized" {
		t.Fatalf("operations = %+v", operations)
	}
}
