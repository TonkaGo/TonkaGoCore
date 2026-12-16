package fields

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func jsonValue(t *testing.T, raw string) any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	return value
}

func schemaErr(t *testing.T, err error) SchemaError {
	t.Helper()
	var se *SchemaError
	if !errors.As(err, &se) {
		t.Fatalf("want SchemaError, got %v", err)
	}
	return *se
}

func validationErr(t *testing.T, err error) *ValidationErrors {
	t.Helper()
	var ve *ValidationErrors
	if !errors.As(err, &ve) {
		t.Fatalf("want ValidationErrors, got %v", err)
	}
	return ve
}

func newsDefinition(t *testing.T) ClassDefinition {
	t.Helper()
	definition, err := ParseClassDefinition(jsonValue(t, `{
		"name": "NewsArticle",
		"fields": [
			{ "name": "title", "type": "input", "required": true, "localized": true },
			{ "name": "teaser", "type": "textarea", "localized": true },
			{ "name": "body", "type": "wysiwyg", "localized": true },
			{ "name": "date", "type": "date", "required": true },
			{ "name": "image", "type": "asset", "allowed": ["image"] },
			{ "name": "related", "type": "relations", "allowed_classes": ["NewsArticle"] },
			{ "name": "category", "type": "select", "options": ["Allgemein", "Technik"] }
		]
	}`))
	if err != nil {
		t.Fatalf("definition is valid: %v", err)
	}
	return definition
}

func TestParsesTheArchitectureExample(t *testing.T) {
	definition := newsDefinition(t)
	if definition.Name != "NewsArticle" {
		t.Fatalf("name = %q", definition.Name)
	}
	if len(definition.Fields) != 7 {
		t.Fatalf("fields = %d, want 7", len(definition.Fields))
	}
	title := definition.Field("title")
	if title == nil || !title.Required || !title.Localized {
		t.Fatalf("title = %+v", title)
	}
	if category := definition.Field("category"); category == nil || category.FieldType != FieldSelect {
		t.Fatalf("category = %+v", category)
	}
	if date := definition.Field("date"); date == nil || date.FieldType != FieldDate {
		t.Fatalf("date = %+v", date)
	}
}

func TestMixedRelationValuesAndFilters(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{"fields":[
		{"name":"links","type":"relations","allowed":["object","asset","document"],
		 "allowed_asset_types":["image"],"allowed_document_types":["document"]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := ValidateObjectData(definition, jsonValue(t, `{"links":[12,{"type":"asset","id":13},{"type":"document","id":14}]}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"links": []any{int64(12), map[string]any{"type": "asset", "id": int64(13)}, map[string]any{"type": "document", "id": int64(14)}}}
	if !reflect.DeepEqual(normalized, want) {
		t.Fatalf("normalized = %#v, want %#v", normalized, want)
	}
	for _, invalid := range []string{
		`{"links":[{"type":"asset","id":0}]}`,
		`{"links":[{"type":"other","id":1}]}`,
		`{"links":[{"type":"asset","id":1,"path":"/x"}]}`,
	} {
		if _, err := ValidateObjectData(definition, jsonValue(t, invalid), nil); err == nil {
			t.Fatalf("invalid value %s accepted", invalid)
		}
	}
	for _, invalid := range []string{
		`{"fields":[{"name":"link","type":"relation","allowed":["assets"]}]}`,
		`{"fields":[{"name":"link","type":"relation","allowed_asset_types":["images"]}]}`,
		`{"fields":[{"name":"link","type":"relation","allowed_document_types":["pages"]}]}`,
	} {
		if _, err := ParseClassDefinition(jsonValue(t, invalid)); err == nil {
			t.Fatalf("invalid filter %s accepted", invalid)
		}
	}
}

func TestNameIsOptionalInJSON(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "title", "type": "input" } ]
	}`))
	if err != nil {
		t.Fatalf("name is optional: %v", err)
	}
	if definition.Name != "" {
		t.Fatalf("name = %q, want empty", definition.Name)
	}
}

func TestClassInheritanceOption(t *testing.T) {
	for _, test := range []struct {
		definition string
		want       bool
		valid      bool
	}{
		{`{"fields":[]}`, false, true},
		{`{"fields":[],"allow_inheritance":true}`, true, true},
		{`{"fields":[],"allow_inheritance":false}`, false, true},
		{`{"fields":[],"allow_inheritance":"true"}`, false, false},
		{`{"fields":[],"allow_inheritance":null}`, false, false},
	} {
		definition, err := ParseClassDefinition(jsonValue(t, test.definition))
		if (err == nil) != test.valid || (err == nil && definition.AllowInheritance != test.want) {
			t.Errorf("ParseClassDefinition(%s) = %+v, %v", test.definition, definition, err)
		}
	}
}

func TestParsesClassLayoutAndTranslationKeys(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [
			{ "name": "title", "type": "input", "title": "Titel", "title_key": "article.title", "tooltip_key": "article.title.help" },
			{ "name": "slug", "type": "input" }
		],
		"layout": [
			{
				"type": "tabs",
				"children": [
					{
						"type": "tab",
						"title": "Inhalt",
						"title_key": "article.content",
						"children": [
							{ "type": "field", "field": "title" },
							{ "type": "group", "title": "Adresse", "children": [
								{ "type": "field", "field": "slug" }
							] }
						]
					}
				]
			}
		]
	}`))
	if err != nil {
		t.Fatalf("definition is valid: %v", err)
	}
	if definition.Fields[0].TitleKey != "article.title" || definition.Fields[0].TooltipKey != "article.title.help" {
		t.Fatalf("field translation keys = %+v", definition.Fields[0])
	}
	if len(definition.Layout) != 1 || definition.Layout[0].Type != "tabs" {
		t.Fatalf("layout = %+v", definition.Layout)
	}
	tab := definition.Layout[0].Children[0]
	if tab.Type != "tab" || tab.TitleKey != "article.content" || len(tab.Children) != 2 {
		t.Fatalf("tab = %+v", tab)
	}
}

func TestLocalizedFieldsLayoutMarksNestedFieldsLocalized(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [
			{ "name": "title", "type": "input" },
			{ "name": "slug", "type": "input" }
		],
		"layout": [
			{ "type": "localizedfields", "children": [
				{ "type": "group", "title": "Content", "children": [
					{ "type": "field", "field": "title" }
				] }
			] },
			{ "type": "field", "field": "slug" }
		]
	}`))
	if err != nil {
		t.Fatalf("definition is valid: %v", err)
	}
	if title := definition.Field("title"); title == nil || !title.Localized {
		t.Fatalf("title should inherit localization from its container: %+v", title)
	}
	if slug := definition.Field("slug"); slug == nil || slug.Localized {
		t.Fatalf("slug should remain non-localized: %+v", slug)
	}
	if definition.Layout[0].Title != "Lokalisierte Felder" {
		t.Fatalf("container title = %q", definition.Layout[0].Title)
	}
}

func TestRejectsInvalidLayoutFieldReferences(t *testing.T) {
	tests := []struct {
		name   string
		layout string
	}{
		{
			name:   "unknown field",
			layout: `[{"type":"field","field":"missing"}]`,
		},
		{
			name:   "duplicate field",
			layout: `[{"type":"field","field":"title"},{"type":"field","field":"title"}]`,
		},
		{
			name:   "omitted field",
			layout: `[{"type":"field","field":"title"}]`,
		},
		{
			name:   "tab outside tabs",
			layout: `[{"type":"tab","title":"Inhalt","children":[]}]`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseClassDefinition(jsonValue(t, `{
				"fields": [
					{ "name": "title", "type": "input" },
					{ "name": "slug", "type": "input" }
				],
				"layout": `+test.layout+`
			}`))
			if err == nil {
				t.Fatal("expected invalid layout")
			}
		})
	}
}

func TestRejectsInvalidClassTranslationKey(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "title", "type": "input", "title_key": "Article.Title" } ]
	}`))
	if got := schemaErr(t, err); got.Kind != KindInvalidProperty {
		t.Fatalf("error = %+v, want invalid property", got)
	}
}

func TestRejectsUnknownFieldType(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "title", "type": "nosuchtype" } ]
	}`))
	want := SchemaError{Kind: KindUnknownFieldType, Value: "nosuchtype"}
	if got := schemaErr(t, err); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRejectsDuplicateField(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [
			{ "name": "title", "type": "input" },
			{ "name": "title", "type": "textarea" }
		]
	}`))
	want := SchemaError{Kind: KindDuplicateField, Value: "title"}
	if got := schemaErr(t, err); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRejectsReservedFieldName(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "path", "type": "input" } ]
	}`))
	want := SchemaError{Kind: KindReservedField, Value: "path"}
	if got := schemaErr(t, err); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRejectsInvalidFieldName(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "my title", "type": "input" } ]
	}`))
	want := SchemaError{Kind: KindInvalidFieldName, Value: "my title"}
	if got := schemaErr(t, err); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRejectsSelectWithoutOptions(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "category", "type": "select" } ]
	}`))
	want := SchemaError{Kind: KindMissingOptions, Value: "select"}
	if got := schemaErr(t, err); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRejectsUnknownProperty(t *testing.T) {
	_, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "title", "type": "input", "requird": true } ]
	}`))
	got := schemaErr(t, err)
	if got.Kind != KindUnknownProperty {
		t.Fatalf("kind = %q, want %q", got.Kind, KindUnknownProperty)
	}
	if got.Property != "requird" || got.Context != "field #0" {
		t.Fatalf("property/context = %q/%q", got.Property, got.Context)
	}
}

func TestValidatesAndNormalizesObjectData(t *testing.T) {
	definition := newsDefinition(t)
	data := jsonValue(t, `{
		"title": { "de": "Hallo", "en": "Hello" },
		"date": "2026-12-03",
		"category": "Technik",
		"image": "12",
		"related": [1, "2"],
		"teaser": { "de": "Kurz" }
	}`)

	normalized, err := ValidateObjectData(definition, data, nil)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	root := normalized.(map[string]any)
	title := root["title"].(map[string]any)
	if title["de"] != "Hallo" {
		t.Fatalf("title.de = %v", title["de"])
	}
	if root["date"] != "2026-12-03" {
		t.Fatalf("date = %v", root["date"])
	}
	if root["category"] != "Technik" {
		t.Fatalf("category = %v", root["category"])
	}
	if root["image"] != int64(12) {
		t.Fatalf("image = %v (%T)", root["image"], root["image"])
	}
	if !reflect.DeepEqual(root["related"], []any{int64(1), int64(2)}) {
		t.Fatalf("related = %v", root["related"])
	}
	if _, present := root["body"]; present {
		t.Fatalf("body must be absent")
	}
}

func TestRejectsMissingRequiredFields(t *testing.T) {
	definition := newsDefinition(t)
	_, err := ValidateObjectData(definition, jsonValue(t, `{ "teaser": "x" }`), nil)
	fields := validationErr(t, err).Fields()
	if !reflect.DeepEqual(fields["date"], []string{"required"}) {
		t.Fatalf("date = %v", fields["date"])
	}
	if !reflect.DeepEqual(fields["title"], []string{"required"}) {
		t.Fatalf("title = %v", fields["title"])
	}
}

func TestRejectsUnknownAndInvalidValues(t *testing.T) {
	definition := newsDefinition(t)
	data := jsonValue(t, `{
		"title": { "de": "Hallo" },
		"date": "not-a-date",
		"category": "Unbekannt",
		"colour": "red"
	}`)
	_, err := ValidateObjectData(definition, data, nil)
	fields := validationErr(t, err).Fields()
	if !reflect.DeepEqual(fields["date"], []string{"type"}) {
		t.Fatalf("date = %v", fields["date"])
	}
	if !reflect.DeepEqual(fields["category"], []string{"option"}) {
		t.Fatalf("category = %v", fields["category"])
	}
	if !reflect.DeepEqual(fields["colour"], []string{"unknown_field"}) {
		t.Fatalf("colour = %v", fields["colour"])
	}
	if _, present := fields["title"]; present {
		t.Fatalf("title must have no errors")
	}
}

func TestEnforcesLanguageAllowlist(t *testing.T) {
	definition := newsDefinition(t)
	data := jsonValue(t, `{ "title": { "de": "Hallo", "fr": "Bonjour" }, "date": "2026-12-03" }`)
	languages := []string{"de", "en"}
	_, err := ValidateObjectData(definition, data, languages)
	fields := validationErr(t, err).Fields()
	if !reflect.DeepEqual(fields["title"], []string{"unknown_language"}) {
		t.Fatalf("title = %v", fields["title"])
	}
}

func TestRequiredLocalizedFieldNeedsAValue(t *testing.T) {
	definition := newsDefinition(t)
	data := jsonValue(t, `{ "title": { "de": "" }, "date": "2026-12-03" }`)
	_, err := ValidateObjectData(definition, data, nil)
	fields := validationErr(t, err).Fields()
	if !reflect.DeepEqual(fields["title"], []string{"required"}) {
		t.Fatalf("title = %v", fields["title"])
	}
}

func TestRejectsNonObjectData(t *testing.T) {
	definition := newsDefinition(t)
	_, err := ValidateObjectData(definition, jsonValue(t, `"just a string"`), nil)
	fields := validationErr(t, err).Fields()
	if !reflect.DeepEqual(fields["$"], []string{"type"}) {
		t.Fatalf("$ = %v", fields["$"])
	}
}

func TestCheckboxAcceptsHTMLValues(t *testing.T) {
	definition, err := ParseClassDefinition(jsonValue(t, `{
		"fields": [ { "name": "active", "type": "checkbox" } ]
	}`))
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	normalized, err := ValidateObjectData(definition, jsonValue(t, `{ "active": "on" }`), nil)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if got := normalized.(map[string]any)["active"]; got != true {
		t.Fatalf("active = %v (%T), want true", got, got)
	}
}

func TestRejectsInvalidDates(t *testing.T) {
	if !isISODate("2026-12-03") {
		t.Fatal("2026-12-03 is valid")
	}
	if isISODate("2026-02-31") {
		t.Fatal("2026-02-31 is invalid")
	}
	if isISODate("2026-02-29") {
		t.Fatal("2026-02-29 is invalid (2026 is no leap year)")
	}
	if !isISODate("2028-02-29") {
		t.Fatal("2028-02-29 is valid")
	}
	if isISODate("26-12-03") {
		t.Fatal("26-12-03 is invalid")
	}
}
