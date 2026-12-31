package bundle

import (
	"context"
	"encoding/json"
	"html/template"
	"io/fs"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// PageControllerProvider is an optional Bundle extension point: the
// controllers of the page templates that ship with the bundle. A project
// registration for the same template or key replaces the one of the
// bundle.
type PageControllerProvider interface {
	PageControllers() []site.Registration
}

// TemplateProvider is an optional Bundle extension point: page and email
// templates that ship inside the bundle, named like project templates
// (site/documents/shop-cart.html). A project template with the same name
// wins. Without the bundle its templates are gone, no file stays behind.
type TemplateProvider interface {
	Templates() fs.FS
}

// TemplateFuncProvider is an optional Bundle extension point: functions for
// the templates of pages, emails and bricks. A name starts with the key of the
// bundle, for example shopPrice, so that two bundles never collide. A project
// function with the same name wins (tonkago.WithTemplateFuncs); export the Go
// function too, so that the project can build on it.
type TemplateFuncProvider interface {
	TemplateFuncs() template.FuncMap
}

// Schema describes the classes, field collections and select lists of a
// bundle. The JSON form is the one of the schema export in Studio.
type Schema struct {
	Classes          []SchemaClass      `json:"classes"`
	FieldCollections []SchemaCollection `json:"fieldcollections"`
	SelectOptions    []SchemaOptions    `json:"selectoptions"`
}

// SchemaClass is one object class.
type SchemaClass struct {
	Key        string          `json:"key"`
	Name       string          `json:"name"`
	GroupName  string          `json:"group_name"`
	Icon       string          `json:"icon"`
	Definition json.RawMessage `json:"definition"`
}

// SchemaCollection is one field collection; Fields has the form
// {"fields": [...]}.
type SchemaCollection struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	GroupName string          `json:"group_name"`
	Fields    json.RawMessage `json:"fields"`
}

// SchemaOptions is one select list with its options.
type SchemaOptions struct {
	Key       string          `json:"key"`
	Title     string          `json:"title"`
	GroupName string          `json:"group_name"`
	Options   json.RawMessage `json:"options"`
}

// SchemaHost is an optional host extension (type assertion on the host)
// for bundles that set up and remove their own data model. Both calls
// need the right to manage classes.
type SchemaHost interface {
	// InstallSchema creates what is missing. An existing class or
	// collection only gets the fields it lacks, a select field or list the
	// options it lacks; other changes of the operator stay.
	InstallSchema(ctx context.Context, access Access, schema Schema) error
	// RemoveSchema deletes the entries of the schema by key; missing ones
	// are skipped. A class that still has objects gives ErrConflict, and
	// nothing after it is removed.
	RemoveSchema(ctx context.Context, access Access, schema Schema) error
}

// TranslationHost is an optional host extension for bundles whose editors
// write texts for visitors.
type TranslationHost interface {
	// RegisterTranslations adds missing texts to the translation domain
	// named like the bundle, in the default language. Editors translate them
	// in Studio under Translations. Saved translations stay. It needs a
	// signed-in user or a system access.
	RegisterTranslations(ctx context.Context, access Access, texts []string) error
}

// DocumentLinkHost is an optional host extension: LinkTranslation joins
// two pages of one site as language versions of each other.
type DocumentLinkHost interface {
	LinkTranslation(ctx context.Context, access Access, sourceID, targetID int64) error
}
