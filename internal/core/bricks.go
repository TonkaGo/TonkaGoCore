package core

// Bricks (ARCHITECTURE.md §6.2, Phase 4): templates define editable areas
// ("areas"); each area holds an ordered list of brick instances. A brick
// type is a separate extension registered by the template bundle; the
// studio renders add/sort/remove/cut/copy/paste per area.

// Area names are defined by the page template (e.g. "content", "sidebar").
// The editable row (document_editables) stores one area per row:
// name = "areas:<area>", type = "block", data = {"bricks": [...]}.

// BrickInstance is one brick inside an area.
type BrickInstance struct {
	ID   string                 `json:"id"`   // stable within the document (uuid or counter)
	Type string                 `json:"type"` // brick type key
	Data map[string]interface{} `json:"data"`
}

// AreaContent is the stored shape of one editable area.
type AreaContent struct {
	Bricks []BrickInstance `json:"bricks"`
}

// BrickType describes one registered brick type for the studio.
type BrickType struct {
	Key         string `json:"key"`   // 'headline', 'richtext', 'gallery', ...
	Label       string `json:"label"` // display label (translatable via translations)
	Description string `json:"description,omitempty"`
	// Fields describes the editable fields of the brick; the studio
	// renders inputs per field (input, textarea, wysiwyg, asset, ...).
	Fields []BrickField `json:"fields"`
	// Settings are edited separately in the brick settings dialog.
	Settings []BrickField `json:"settings,omitempty"`
	// CSS and Scripts list simple file names shipped next to the brick's
	// render.html; the site emits them as /brick-assets/{key}/{file}
	// URLs when the brick is used on a page (ARCHITECTURE.md
	// §Erweiterbarkeit).
	CSS     []string `json:"css,omitempty"`
	Scripts []string `json:"scripts,omitempty"`
	// EditorKind steers the studio widget for disk-loaded editable
	// types (textarea, select, ...); empty means the studio default.
	EditorKind string `json:"editor_kind,omitempty"`
	// Icon is a Material Symbols name shown in the studio palette.
	Icon string `json:"icon,omitempty"`
	// Category groups the palette (text, media, layout, navigation, …).
	Category string `json:"category,omitempty"`
	// Translations are the manifest's own texts per language: relative
	// keys "label", "description", "fields.<name>.label",
	// "settings.<name>.label", "fields.<name>.options.<value>.label".
	// The manifest's plain texts are the English base.
	Translations map[string]map[string]string `json:"-"`
}

// BrickField is one editable field inside a brick instance.
type BrickField struct {
	Name                 string        `json:"name"`
	Label                string        `json:"label,omitempty"`
	Type                 string        `json:"type"` // input | textarea | wysiwyg | asset | assetlist | link
	Options              []BrickOption `json:"options,omitempty"`
	Toolbar              *[]string     `json:"toolbar,omitempty"`
	Allowed              []string      `json:"allowed,omitempty"`
	AllowedAssetTypes    []string      `json:"allowed_asset_types,omitempty"`
	AllowedDocumentTypes []string      `json:"allowed_document_types,omitempty"`
	AllowedObjectTypes   []string      `json:"allowed_object_types,omitempty"`
	AllowedClasses       []string      `json:"allowed_classes,omitempty"`
	// Display "select" offers all objects of AllowedClasses in a list.
	Display   string `json:"display,omitempty"`
	Recursive bool   `json:"recursive,omitempty"`
	// MaxItems caps multi-value fields (assetlist/relations);
	// 0 means unlimited.
	MaxItems int `json:"max_items,omitempty"`
}

type BrickOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// DocumentAreas is the list of editable areas a template defines.
type DocumentAreas struct {
	Template string   `json:"template"`
	Areas    []string `json:"areas"`
}
