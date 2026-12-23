package editables

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestSelectorFilterValidation(t *testing.T) {
	tests := []struct {
		name  string
		field core.BrickField
		valid bool
	}{
		{"mixed element types", core.BrickField{Type: "element", Allowed: []string{"asset", "document", "object"}, AllowedAssetTypes: []string{"image", "folder"}, AllowedDocumentTypes: []string{"document", "snippet"}, AllowedClasses: []string{"product"}}, true},
		{"filtered asset field", core.BrickField{Type: "assetlist", AllowedAssetTypes: []string{"image", "video"}}, true},
		{"folder in asset field", core.BrickField{Type: "asset", AllowedAssetTypes: []string{"folder"}}, false},
		{"invalid element type", core.BrickField{Type: "element", Allowed: []string{"other"}}, false},
		{"invalid document subtype", core.BrickField{Type: "element", AllowedDocumentTypes: []string{"image"}}, false},
		{"filter on select", core.BrickField{Type: "select", Allowed: []string{"asset"}}, false},
		{"object list", core.BrickField{Type: "element", Display: "select", Allowed: []string{"object"}, AllowedClasses: []string{"product"}}, true},
		{"object list without class", core.BrickField{Type: "element", Display: "select", Allowed: []string{"object"}}, false},
		{"list of documents", core.BrickField{Type: "element", Display: "select", Allowed: []string{"document"}, AllowedClasses: []string{"product"}}, false},
		{"list on a select", core.BrickField{Type: "select", Display: "select"}, false},
		{"unknown display", core.BrickField{Type: "element", Display: "tree", Allowed: []string{"object"}, AllowedClasses: []string{"product"}}, false},
		{"empty class", core.BrickField{Type: "element", AllowedClasses: []string{" "}}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateSelectorFilters(test.field); (err == nil) != test.valid {
				t.Fatalf("validation = %v, valid = %v", err, test.valid)
			}
		})
	}
}
