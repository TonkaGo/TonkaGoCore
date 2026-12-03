package fields

// Class migration analysis (ARCHITECTURE.md §7): renaming or retyping
// fields of a class defines how existing object data migrates. Migratable
// changes are applied to the data; everything else needs an explicit
// confirmation because the stored values are dropped.

import "fmt"

// FieldChangeKind describes how one field changed between two class
// versions.
type FieldChangeKind string

const (
	ChangeUnchanged   FieldChangeKind = "unchanged"
	ChangeAdded       FieldChangeKind = "added"
	ChangeRemoved     FieldChangeKind = "removed"
	ChangeRenamed     FieldChangeKind = "renamed"
	ChangeTypeChanged FieldChangeKind = "type_changed"
)

// FieldChange is the analysis of one field of a class update.
type FieldChange struct {
	Kind      FieldChangeKind
	OldName   string
	NewName   string
	OldType   string
	NewType   string
	Localized bool
	Required  bool
	// Migratable reports whether the stored values survive the change
	// (renames move the values, compatible type changes keep them).
	Migratable bool
	// Reason explains a non-migratable change for the UI warning.
	Reason string
}

// DataLoss reports whether at least one change drops stored values.
func DataLoss(changes []FieldChange) bool {
	for _, change := range changes {
		if (change.Kind == ChangeRemoved || change.Kind == ChangeTypeChanged) && !change.Migratable {
			return true
		}
	}
	return false
}

// DiffClassDefinition compares the old and the new definition field by
// field. A removed and an added field with the same type and flags are
// paired as a rename; compatible type changes keep the values.
func DiffClassDefinition(old, new ClassDefinition) []FieldChange {
	var changes []FieldChange
	usedNew := make(map[int]bool)

	for i := range old.Fields {
		oldField := old.Fields[i]
		if newIndex, found := findField(new, oldField.Name); found {
			newField := new.Fields[newIndex]
			usedNew[newIndex] = true
			if oldField.FieldType == newField.FieldType {
				changes = append(changes, FieldChange{
					Kind: ChangeUnchanged, OldName: oldField.Name, NewName: newField.Name,
					OldType: string(oldField.FieldType), NewType: string(newField.FieldType),
					Localized: oldField.Localized, Required: oldField.Required, Migratable: true,
				})
				continue
			}
			if migratable, reason := typeCompatibility(oldField.FieldType, newField.FieldType); migratable {
				changes = append(changes, FieldChange{
					Kind: ChangeTypeChanged, OldName: oldField.Name, NewName: newField.Name,
					OldType: string(oldField.FieldType), NewType: string(newField.FieldType),
					Localized: oldField.Localized, Required: oldField.Required,
					Migratable: true, Reason: reason,
				})
				continue
			}
			changes = append(changes, FieldChange{
				Kind: ChangeTypeChanged, OldName: oldField.Name, NewName: newField.Name,
				OldType: string(oldField.FieldType), NewType: string(newField.FieldType),
				Localized: oldField.Localized, Required: oldField.Required, Migratable: false,
				Reason: fmt.Sprintf("Typwechsel %s → %s kann die Werte nicht erhalten", oldField.FieldType, newField.FieldType),
			})
			continue
		}
		// Renamed? Same type and flags in the new definition.
		if newIndex, found := findRenameCandidate(new, oldField, usedNew); found {
			newField := new.Fields[newIndex]
			usedNew[newIndex] = true
			changes = append(changes, FieldChange{
				Kind: ChangeRenamed, OldName: oldField.Name, NewName: newField.Name,
				OldType: string(oldField.FieldType), NewType: string(newField.FieldType),
				Localized: oldField.Localized, Required: oldField.Required, Migratable: true,
			})
			continue
		}
		changes = append(changes, FieldChange{
			Kind: ChangeRemoved, OldName: oldField.Name, NewType: string(oldField.FieldType),
			Localized: oldField.Localized, Required: oldField.Required, Migratable: false,
			Reason: "Feld entfernt — die gespeicherten Werte werden gelöscht",
		})
	}

	for i := range new.Fields {
		if usedNew[i] {
			continue
		}
		changes = append(changes, FieldChange{
			Kind: ChangeAdded, NewName: new.Fields[i].Name, NewType: string(new.Fields[i].FieldType),
		})
	}
	return changes
}

// MigrationOperation is one data migration instruction for the store.
type MigrationOperation struct {
	Kind string // rename | wrap | drop
	From string
	To   string
}

// BuildMigrationOperations translates the analysis into store operations;
// removed fields and incompatible type changes drop the stored values.
func BuildMigrationOperations(changes []FieldChange) []MigrationOperation {
	var operations []MigrationOperation
	for _, change := range changes {
		switch change.Kind {
		case ChangeRenamed:
			operations = append(operations, MigrationOperation{Kind: "rename", From: change.OldName, To: change.NewName})
		case ChangeTypeChanged:
			if change.Migratable {
				operations = append(operations, MigrationOperation{Kind: "wrap", From: change.OldName, To: change.NewName})
			} else {
				operations = append(operations, MigrationOperation{Kind: "drop", From: change.NewName})
			}
		case ChangeRemoved:
			operations = append(operations, MigrationOperation{Kind: "drop", From: change.OldName})
		}
	}
	return operations
}

func findField(definition ClassDefinition, name string) (int, bool) {
	for i := range definition.Fields {
		if definition.Fields[i].Name == name {
			return i, true
		}
	}
	return 0, false
}

func findRenameCandidate(new ClassDefinition, oldField FieldDefinition, used map[int]bool) (int, bool) {
	for i := range new.Fields {
		if used[i] {
			continue
		}
		candidate := new.Fields[i]
		if candidate.FieldType == oldField.FieldType && candidate.Localized == oldField.Localized && candidate.Required == oldField.Required {
			return i, true
		}
	}
	return 0, false
}

// typeCompatibility decides whether a type change keeps the stored values.
func typeCompatibility(old, new FieldType) (bool, string) {
	textFamily := func(t FieldType) bool {
		return t == FieldInput || t == FieldTextarea || t == FieldWysiwyg
	}
	switch {
	case old == new:
		return true, ""
	case textFamily(old) && textFamily(new):
		return true, ""
	case old == FieldDate && textFamily(new), textFamily(old) && new == FieldDate:
		return true, ""
	case old == FieldSelect && new == FieldMultiselect:
		return true, "Einzelwert wird in eine Liste umgewandelt"
	case old == FieldAsset && new == FieldRelation:
		return true, ""
	case old == FieldRelation && new == FieldAsset:
		return true, ""
	case old == FieldAssets && new == FieldRelations:
		return true, ""
	case old == FieldRelations && new == FieldAssets:
		return true, ""
	default:
		return false, ""
	}
}
