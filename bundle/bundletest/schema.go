package bundletest

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// CheckSchema applies the rules of the CMS to the classes and field
// collections of a bundle, so a test finds a wrong definition before an
// installation does.
func CheckSchema(schema bundle.Schema) error {
	var problems []error
	check := func(kind, key string, definition json.RawMessage) {
		var value any
		err := json.Unmarshal(definition, &value)
		if err == nil {
			_, err = fields.ParseClassDefinition(value)
		}
		if err != nil {
			problems = append(problems, fmt.Errorf("%s %s: %w", kind, key, err))
		}
	}
	for _, class := range schema.Classes {
		if !fields.IsIdentifier(class.Key) || !fields.IsClassName(class.Name) {
			problems = append(problems, fmt.Errorf("class %s: key and name %q must be identifiers", class.Key, class.Name))
		}
		check("class", class.Key, class.Definition)
	}
	for _, collection := range schema.FieldCollections {
		check("field collection", collection.Key, collection.Fields)
	}
	return errors.Join(problems...)
}
