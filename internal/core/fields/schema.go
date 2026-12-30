package fields

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// SchemaError kinds (machine-readable, see Error() for the messages).
const (
	KindNotAnObject      = "not_an_object"
	KindInvalidClassName = "invalid_class_name"
	KindInvalidFieldName = "invalid_field_name"
	KindMissingProperty  = "missing_property"
	KindInvalidProperty  = "invalid_property"
	KindUnknownProperty  = "unknown_property"
	KindUnknownFieldType = "unknown_field_type"
	KindDuplicateField   = "duplicate_field"
	KindMissingOptions   = "missing_options"
	KindReservedField    = "reserved_field_name"
)

// SchemaError reports a problem while parsing a class definition.
type SchemaError struct {
	Kind     string
	Property string
	Context  string
	Value    string
}

func (e *SchemaError) Error() string {
	switch e.Kind {
	case KindNotAnObject:
		return "class definition must be a JSON object"
	case KindInvalidClassName:
		return "invalid class name: " + e.Value
	case KindInvalidFieldName:
		return "invalid field name: " + e.Value
	case KindMissingProperty:
		return "missing required property: " + e.Property
	case KindInvalidProperty:
		return fmt.Sprintf("invalid property '%s': %s", e.Property, e.Context)
	case KindUnknownProperty:
		return fmt.Sprintf("unknown property '%s' in %s", e.Property, e.Context)
	case KindUnknownFieldType:
		return "unknown field type: " + e.Value
	case KindDuplicateField:
		return "duplicate field: " + e.Value
	case KindMissingOptions:
		return "field type " + e.Value + " requires at least one option"
	case KindReservedField:
		return "reserved field name: " + e.Value
	default:
		return "schema error: " + e.Kind
	}
}

// FieldDefinition is one field of a class definition.
type FieldDefinition struct {
	Name      string    `json:"name"`
	FieldType FieldType `json:"type"`
	Required  bool      `json:"required,omitempty"`
	Localized bool      `json:"localized,omitempty"`
	// Locked ("not editable") makes the studio treat the field as
	// read-only: only code, or an admin in admin mode, may change it.
	// newsletterconfirmed fields are locked implicitly.
	Locked  bool     `json:"locked,omitempty"`
	Options []string `json:"options,omitempty"`
	// OptionsProvider names a select option list (Editor Select
	// Options); when set, the object service resolves the list
	// values into Options before validation and the studio loads
	// value/label pairs for the editor. Static Options win when
	// both are set is not allowed by the parser (provider only).
	OptionsProvider      string   `json:"options_provider,omitempty"`
	AllowedClasses       []string `json:"allowed_classes,omitempty"`
	Allowed              []string `json:"allowed,omitempty"`
	AllowedAssetTypes    []string `json:"allowed_asset_types,omitempty"`
	AllowedDocumentTypes []string `json:"allowed_document_types,omitempty"`
	// Presentation metadata for the class and object editors.
	Title      string `json:"title,omitempty"`       // display label, defaults to the name
	TitleKey   string `json:"title_key,omitempty"`   // optional translations-table key
	Tooltip    string `json:"tooltip,omitempty"`     // hint text under the field
	TooltipKey string `json:"tooltip_key,omitempty"` // optional translations-table key
	// MaxItems caps multi-value reference fields (relations/assets);
	// 0/unset means unlimited. Single fields are capped at 1 by shape.
	MaxItems int    `json:"max_items,omitempty"`
	Width    string `json:"width,omitempty"` // "" | "half" | "third" (form layout)
	// Rules are checked when publishing, see rules.go.
	Min       *float64 `json:"min,omitempty"`        // number
	Max       *float64 `json:"max,omitempty"`        // number
	MinLength int      `json:"min_length,omitempty"` // input, textarea
	MaxLength int      `json:"max_length,omitempty"` // input, textarea
	Pattern   string   `json:"pattern,omitempty"`    // input, textarea; matches the whole value
	// Completeness counts the field in the completeness of an object;
	// required fields always count.
	Completeness bool `json:"completeness,omitempty"`

	compiled *regexp.Regexp // Pattern, set by the parser
}

// StudioLocked reports whether the studio may not edit the field: the
// explicit flag, or a field type that only code or a confirmation flow
// sets (double opt-in).
func (f FieldDefinition) StudioLocked() bool {
	return f.Locked || f.FieldType == FieldNewsletterConfirmed
}

// LayoutNode arranges class fields in the object editor without nesting
// or changing the stored object-data shape.
type LayoutNode struct {
	Type       string       `json:"type"`
	Field      string       `json:"field,omitempty"`
	Title      string       `json:"title,omitempty"`
	TitleKey   string       `json:"title_key,omitempty"`
	Tooltip    string       `json:"tooltip,omitempty"`
	TooltipKey string       `json:"tooltip_key,omitempty"`
	Children   []LayoutNode `json:"children,omitempty"`
}

// ClassDefinition is a parsed class definition (ARCHITECTURE.md §7).
type ClassDefinition struct {
	Name             string            `json:"name,omitempty"`
	AllowInheritance bool              `json:"allow_inheritance,omitempty"`
	Fields           []FieldDefinition `json:"fields"`
	Layout           []LayoutNode      `json:"layout,omitempty"`
}

// reservedFieldNames collide with columns of the objects table.
var reservedFieldNames = []string{
	"id",
	"parent_id",
	"key",
	"path",
	"type",
	"class_id",
	"published",
	"data",
	"sort_index",
	"created_by",
	"created_at",
	"updated_at",
}

func isIdentifier(raw string) bool {
	if len(raw) == 0 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		asciiLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		asciiDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !asciiLetter && c != '_' {
				return false
			}
			continue
		}
		if !asciiLetter && !asciiDigit && c != '_' {
			return false
		}
	}
	return true
}

func isClassName(raw string) bool {
	if len(raw) == 0 {
		return false
	}
	c := raw[0]
	asciiLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	if !asciiLetter {
		return false
	}
	return isIdentifier(raw)
}

// parseU32 parses an unsigned decimal with an optional leading '+' (the
// historical behavior of date validation).
func parseU32(s string) (uint32, bool) {
	s = strings.TrimPrefix(s, "+")
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(n), true
}

func isISODate(raw string) bool {
	if len(raw) != 10 || raw[4] != '-' || raw[7] != '-' {
		return false
	}
	year, okYear := parseU32(raw[0:4])
	month, okMonth := parseU32(raw[5:7])
	day, okDay := parseU32(raw[8:10])
	if !okYear || !okMonth || !okDay {
		return false
	}
	if month < 1 || month > 12 {
		return false
	}
	leap := year%4 == 0 && (year%100 != 0 || year%400 == 0)
	var days uint32
	switch month {
	case 1, 3, 5, 7, 8, 10, 12:
		days = 31
	case 4, 6, 9, 11:
		days = 30
	case 2:
		if leap {
			days = 29
		} else {
			days = 28
		}
	}
	return day >= 1 && day <= days
}

func invalidProperty(property, context string) *SchemaError {
	return &SchemaError{Kind: KindInvalidProperty, Property: property, Context: context}
}

func parseStringArray(value any, context, property string) ([]string, error) {
	array, ok := value.([]any)
	if !ok {
		return nil, invalidProperty(property, context+" must be an array")
	}
	items := make([]string, 0, len(array))
	for _, item := range array {
		text, ok := item.(string)
		if !ok {
			return nil, invalidProperty(property, context+" entries must be strings")
		}
		items = append(items, text)
	}
	return items, nil
}

func parseBool(value any, context, property string) (bool, error) {
	flag, ok := value.(bool)
	if !ok {
		return false, invalidProperty(property, context+" must be a boolean")
	}
	return flag, nil
}

func ensureKnownKeys(object map[string]any, known []string, context string) error {
	for _, key := range sortedStringKeys(object) {
		if !slices.Contains(known, key) {
			return &SchemaError{Kind: KindUnknownProperty, Property: key, Context: context}
		}
	}
	return nil
}

func sortedStringKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// ParseClassDefinition parses a class definition from its JSON representation.
// The input must be a value decoded with json.Decoder.UseNumber.
func ParseClassDefinition(raw any) (ClassDefinition, error) {
	object, ok := raw.(map[string]any)
	if !ok {
		return ClassDefinition{}, &SchemaError{Kind: KindNotAnObject}
	}
	if err := ensureKnownKeys(object, []string{"name", "allow_inheritance", "fields", "layout"}, "class definition"); err != nil {
		return ClassDefinition{}, err
	}

	var allowInheritance bool
	if value, present := object["allow_inheritance"]; present {
		var ok bool
		allowInheritance, ok = value.(bool)
		if !ok {
			return ClassDefinition{}, invalidProperty("allow_inheritance", "must be a boolean")
		}
	}

	var name string
	if value, present := object["name"]; present {
		text, ok := value.(string)
		if !ok {
			return ClassDefinition{}, &SchemaError{Kind: KindNotAnObject}
		}
		if !isClassName(text) {
			return ClassDefinition{}, &SchemaError{Kind: KindInvalidClassName, Value: text}
		}
		name = text
	}

	fieldsValue, present := object["fields"]
	if !present {
		return ClassDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "fields"}
	}
	entries, ok := fieldsValue.([]any)
	if !ok {
		return ClassDefinition{}, invalidProperty("fields", "must be an array")
	}

	fields := make([]FieldDefinition, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for index, entry := range entries {
		field, err := parseField(entry, index)
		if err != nil {
			return ClassDefinition{}, err
		}
		if seen[field.Name] {
			return ClassDefinition{}, &SchemaError{Kind: KindDuplicateField, Value: field.Name}
		}
		seen[field.Name] = true
		fields = append(fields, field)
	}

	var layout []LayoutNode
	if rawLayout, present := object["layout"]; present {
		entries, ok := rawLayout.([]any)
		if !ok {
			return ClassDefinition{}, invalidProperty("layout", "must be an array")
		}
		fieldNames := make(map[string]bool, len(fields))
		for _, field := range fields {
			fieldNames[field.Name] = true
		}
		seenLayoutFields := make(map[string]bool, len(fields))
		nodeCount := 0
		layout = make([]LayoutNode, 0, len(entries))
		for index, entry := range entries {
			node, err := parseLayoutNode(entry, fmt.Sprintf("layout[%d]", index), 1, "", fieldNames, seenLayoutFields, &nodeCount)
			if err != nil {
				return ClassDefinition{}, err
			}
			layout = append(layout, node)
		}
		for _, field := range fields {
			if !seenLayoutFields[field.Name] {
				return ClassDefinition{}, invalidProperty("layout", "field not present in layout: "+field.Name)
			}
		}
		fieldIndexes := make(map[string]int, len(fields))
		for i := range fields {
			fieldIndexes[fields[i].Name] = i
		}
		for _, node := range layout {
			applyLocalizedLayoutFields(node, false, fields, fieldIndexes)
		}
	}

	return ClassDefinition{Name: name, AllowInheritance: allowInheritance, Fields: fields, Layout: layout}, nil
}

func parseField(raw any, index int) (FieldDefinition, error) {
	context := fmt.Sprintf("field #%d", index)
	object, ok := raw.(map[string]any)
	if !ok {
		return FieldDefinition{}, &SchemaError{Kind: KindNotAnObject}
	}
	if err := ensureKnownKeys(object, []string{
		"name", "type", "required", "localized", "options", "options_provider", "allowed_classes", "allowed",
		"allowed_asset_types", "allowed_document_types",
		"title", "title_key", "tooltip", "tooltip_key", "width", "max_items", "locked",
		"min", "max", "min_length", "max_length", "pattern", "completeness",
	}, context); err != nil {
		return FieldDefinition{}, err
	}

	nameValue, present := object["name"]
	if !present {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "name"}
	}
	name, ok := nameValue.(string)
	if !ok {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "name"}
	}
	if !isIdentifier(name) {
		return FieldDefinition{}, &SchemaError{Kind: KindInvalidFieldName, Value: name}
	}
	if slices.Contains(reservedFieldNames, name) {
		return FieldDefinition{}, &SchemaError{Kind: KindReservedField, Value: name}
	}

	typeValue, present := object["type"]
	if !present {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "type"}
	}
	typeName, ok := typeValue.(string)
	if !ok {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingProperty, Property: "type"}
	}
	fieldType, err := ParseFieldType(typeName)
	if err != nil {
		return FieldDefinition{}, err
	}

	var required, localized, locked bool
	var options, allowedClasses, allowed, allowedAssetTypes, allowedDocumentTypes []string
	if value, present := object["required"]; present {
		if required, err = parseBool(value, context, "required"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["locked"]; present {
		if locked, err = parseBool(value, context, "locked"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["localized"]; present {
		if localized, err = parseBool(value, context, "localized"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["options"]; present {
		if options, err = parseStringArray(value, context, "options"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["allowed_classes"]; present {
		if allowedClasses, err = parseStringArray(value, context, "allowed_classes"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["allowed"]; present {
		if allowed, err = parseStringArray(value, context, "allowed"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["allowed_asset_types"]; present {
		if allowedAssetTypes, err = parseStringArray(value, context, "allowed_asset_types"); err != nil {
			return FieldDefinition{}, err
		}
	}
	if value, present := object["allowed_document_types"]; present {
		if allowedDocumentTypes, err = parseStringArray(value, context, "allowed_document_types"); err != nil {
			return FieldDefinition{}, err
		}
	}
	for _, check := range []struct {
		name   string
		values []string
		valid  []string
	}{
		{"allowed_asset_types", allowedAssetTypes, []string{"image", "document", "video", "audio", "other"}},
		{"allowed_document_types", allowedDocumentTypes, []string{"document", "snippet", "link", "email"}},
	} {
		for _, value := range check.values {
			if !slices.Contains(check.valid, value) {
				return FieldDefinition{}, invalidProperty(context+"."+check.name, "unknown type: "+value)
			}
		}
	}
	if fieldType == FieldRelation || fieldType == FieldRelations {
		for _, value := range allowed {
			if !slices.Contains([]string{"object", "asset", "document"}, value) {
				return FieldDefinition{}, invalidProperty(context+".allowed", "unknown element type: "+value)
			}
		}
	}
	if fieldType == FieldAsset || fieldType == FieldAssets {
		for _, value := range allowed {
			if !slices.Contains([]string{"image", "document", "video", "audio", "other"}, value) {
				return FieldDefinition{}, invalidProperty(context+".allowed", "unknown asset type: "+value)
			}
		}
	}

	optionsProvider := ""
	if value, present := object["options_provider"]; present {
		text, ok := value.(string)
		if !ok || !isIdentifier(strings.TrimSpace(text)) {
			return FieldDefinition{}, invalidProperty(context+".options_provider", "must be an identifier")
		}
		optionsProvider = strings.TrimSpace(text)
	}
	if optionsProvider != "" && len(options) > 0 {
		return FieldDefinition{}, invalidProperty(context+".options_provider", "cannot combine with static options")
	}
	if optionsProvider != "" && fieldType != FieldSelect && fieldType != FieldMultiselect {
		return FieldDefinition{}, invalidProperty(context+".options_provider", "only select/multiselect fields can reference a list")
	}
	// A provider reference satisfies RequiresOptions: the values
	// come from the named list at validation time.
	if definition, ok := lookupFieldType(fieldType); ok && definition.RequiresOptions && len(options) == 0 && optionsProvider == "" {
		return FieldDefinition{}, &SchemaError{Kind: KindMissingOptions, Value: string(fieldType)}
	}

	// Field presentation metadata has a field-name fallback and a
	// deliberately narrow width whitelist.
	title := ""
	if value, present := object["title"]; present {
		text, ok := value.(string)
		if !ok {
			return FieldDefinition{}, invalidProperty(context+".title", "must be a string")
		}
		title = strings.TrimSpace(text)
	}
	tooltip := ""
	if value, present := object["tooltip"]; present {
		text, ok := value.(string)
		if !ok {
			return FieldDefinition{}, invalidProperty(context+".tooltip", "must be a string")
		}
		tooltip = strings.TrimSpace(text)
	}
	titleKey, err := parseTranslationKey(object, "title_key", context)
	if err != nil {
		return FieldDefinition{}, err
	}
	tooltipKey, err := parseTranslationKey(object, "tooltip_key", context)
	if err != nil {
		return FieldDefinition{}, err
	}
	width := ""
	if value, present := object["width"]; present {
		text, ok := value.(string)
		if !ok {
			return FieldDefinition{}, invalidProperty(context+".width", "must be a string")
		}
		width = strings.TrimSpace(text)
		if width != "" && width != "half" && width != "third" {
			return FieldDefinition{}, invalidProperty(context+".width", "must be half or third")
		}
	}
	maxItems := 0
	if value, present := object["max_items"]; present {
		var parsed int64
		switch typed := value.(type) {
		case json.Number:
			parsed, err = typed.Int64()
			if err != nil {
				return FieldDefinition{}, invalidProperty(context+".max_items", "must be an integer")
			}
		case float64:
			parsed = int64(typed)
		default:
			return FieldDefinition{}, invalidProperty(context+".max_items", "must be an integer")
		}
		if parsed < 0 {
			return FieldDefinition{}, invalidProperty(context+".max_items", "must be >= 0")
		}
		if parsed > 0 && fieldType != FieldRelations && fieldType != FieldAssets {
			return FieldDefinition{}, invalidProperty(context+".max_items", "only relations/assets fields can limit items")
		}
		maxItems = int(parsed)
	}

	field := FieldDefinition{
		Name:                 name,
		FieldType:            fieldType,
		Required:             required,
		Localized:            localized,
		Locked:               locked,
		Options:              options,
		OptionsProvider:      optionsProvider,
		AllowedClasses:       allowedClasses,
		Allowed:              allowed,
		AllowedAssetTypes:    allowedAssetTypes,
		AllowedDocumentTypes: allowedDocumentTypes,
		Title:                title,
		TitleKey:             titleKey,
		Tooltip:              tooltip,
		TooltipKey:           tooltipKey,
		Width:                width,
		MaxItems:             maxItems,
	}
	if err := parseRules(object, context, &field); err != nil {
		return FieldDefinition{}, err
	}
	return field, nil
}

const (
	maxLayoutDepth = 8
	maxLayoutNodes = 300
)

func parseLayoutNode(
	raw any,
	context string,
	depth int,
	parentType string,
	fieldNames map[string]bool,
	seenFields map[string]bool,
	nodeCount *int,
) (LayoutNode, error) {
	if depth > maxLayoutDepth {
		return LayoutNode{}, invalidProperty(context, "layout nesting exceeds the maximum depth")
	}
	*nodeCount++
	if *nodeCount > maxLayoutNodes {
		return LayoutNode{}, invalidProperty("layout", "contains too many nodes")
	}
	object, ok := raw.(map[string]any)
	if !ok {
		return LayoutNode{}, invalidProperty(context, "must be an object")
	}
	if err := ensureKnownKeys(object, []string{"type", "field", "title", "title_key", "tooltip", "tooltip_key", "children"}, context); err != nil {
		return LayoutNode{}, err
	}
	typeValue, present := object["type"]
	if !present {
		return LayoutNode{}, &SchemaError{Kind: KindMissingProperty, Property: context + ".type"}
	}
	nodeType, ok := typeValue.(string)
	if !ok {
		return LayoutNode{}, invalidProperty(context+".type", "must be a string")
	}
	switch nodeType {
	case "field", "tabs", "tab", "panel", "group", "localizedfields", "heading", "note", "separator":
	default:
		return LayoutNode{}, invalidProperty(context+".type", "unknown layout node type: "+nodeType)
	}
	if parentType == "tabs" && nodeType != "tab" {
		return LayoutNode{}, invalidProperty(context, "tabs may contain only tab nodes")
	}
	if nodeType == "tab" && parentType != "tabs" {
		return LayoutNode{}, invalidProperty(context, "tab nodes must be direct children of tabs")
	}

	node := LayoutNode{Type: nodeType}
	if value, present := object["field"]; present {
		field, ok := value.(string)
		if !ok {
			return LayoutNode{}, invalidProperty(context+".field", "must be a string")
		}
		node.Field = strings.TrimSpace(field)
	}
	if value, present := object["title"]; present {
		title, ok := value.(string)
		if !ok {
			return LayoutNode{}, invalidProperty(context+".title", "must be a string")
		}
		node.Title = strings.TrimSpace(title)
	}
	if value, present := object["tooltip"]; present {
		tooltip, ok := value.(string)
		if !ok {
			return LayoutNode{}, invalidProperty(context+".tooltip", "must be a string")
		}
		node.Tooltip = strings.TrimSpace(tooltip)
	}
	var err error
	node.TitleKey, err = parseTranslationKey(object, "title_key", context)
	if err != nil {
		return LayoutNode{}, err
	}
	node.TooltipKey, err = parseTranslationKey(object, "tooltip_key", context)
	if err != nil {
		return LayoutNode{}, err
	}

	childrenValue, hasChildren := object["children"]
	var childEntries []any
	if hasChildren {
		var ok bool
		childEntries, ok = childrenValue.([]any)
		if !ok {
			return LayoutNode{}, invalidProperty(context+".children", "must be an array")
		}
	}
	switch nodeType {
	case "field":
		if node.Field == "" {
			return LayoutNode{}, &SchemaError{Kind: KindMissingProperty, Property: context + ".field"}
		}
		if !fieldNames[node.Field] {
			return LayoutNode{}, invalidProperty(context+".field", "unknown field: "+node.Field)
		}
		if seenFields[node.Field] {
			return LayoutNode{}, &SchemaError{Kind: KindDuplicateField, Value: node.Field}
		}
		seenFields[node.Field] = true
		if hasChildren {
			return LayoutNode{}, invalidProperty(context+".children", "field nodes cannot have children")
		}
	case "tabs", "tab", "panel", "group", "localizedfields":
		if nodeType == "tabs" && len(childEntries) == 0 {
			return LayoutNode{}, invalidProperty(context+".children", "tabs must contain at least one tab")
		}
		if (nodeType == "tab" || nodeType == "panel" || nodeType == "group") &&
			node.Title == "" && node.TitleKey == "" {
			return LayoutNode{}, invalidProperty(context+".title", "must include a title or translation key")
		}
		node.Children = make([]LayoutNode, 0, len(childEntries))
		for index, child := range childEntries {
			parsed, err := parseLayoutNode(
				child,
				fmt.Sprintf("%s.children[%d]", context, index),
				depth+1,
				nodeType,
				fieldNames,
				seenFields,
				nodeCount,
			)
			if err != nil {
				return LayoutNode{}, err
			}
			node.Children = append(node.Children, parsed)
		}
		if nodeType == "localizedfields" && node.Title == "" && node.TitleKey == "" {
			node.Title = "Lokalisierte Felder"
		}
	case "heading", "note", "separator":
		if node.Field != "" || hasChildren {
			return LayoutNode{}, invalidProperty(context, "leaf layout nodes cannot have a field or children")
		}
		if nodeType != "separator" && node.Title == "" && node.TitleKey == "" {
			return LayoutNode{}, invalidProperty(context+".title", "must include a title or translation key")
		}
	}
	return node, nil
}

func applyLocalizedLayoutFields(node LayoutNode, localized bool, fields []FieldDefinition, indexes map[string]int) {
	localized = localized || node.Type == "localizedfields"
	if localized && node.Type == "field" {
		if index, found := indexes[node.Field]; found {
			fields[index].Localized = true
		}
	}
	for _, child := range node.Children {
		applyLocalizedLayoutFields(child, localized, fields, indexes)
	}
}

func parseTranslationKey(object map[string]any, property, context string) (string, error) {
	value, present := object[property]
	if !present {
		return "", nil
	}
	key, ok := value.(string)
	if !ok {
		return "", invalidProperty(context+"."+property, "must be a string")
	}
	key = strings.TrimSpace(key)
	if key != "" && !validTranslationKey(key) {
		return "", invalidProperty(context+"."+property, "must be a dotted lowercase translation key")
	}
	return key, nil
}

func validTranslationKey(key string) bool {
	for _, part := range strings.Split(key, ".") {
		if part == "" {
			return false
		}
		for i := 0; i < len(part); i++ {
			c := part[i]
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
				continue
			}
			return false
		}
	}
	return true
}

// Field looks up a field by name.
func (c ClassDefinition) Field(name string) *FieldDefinition {
	for i := range c.Fields {
		if c.Fields[i].Name == name {
			return &c.Fields[i]
		}
	}
	return nil
}

// FieldNames returns the names of all fields, in definition order.
func (c ClassDefinition) FieldNames() []string {
	names := make([]string, 0, len(c.Fields))
	for i := range c.Fields {
		names = append(names, c.Fields[i].Name)
	}
	return names
}

// ValidationErrors holds field-level validation errors, keyed by field name
// (ARCHITECTURE.md §14 error format).
type ValidationErrors struct {
	fields map[string][]string
}

// Push records an error code for a field.
func (v *ValidationErrors) Push(field, code string) {
	if v.fields == nil {
		v.fields = make(map[string][]string)
	}
	v.fields[field] = append(v.fields[field], code)
}

// IsEmpty reports whether no errors were recorded.
func (v *ValidationErrors) IsEmpty() bool {
	return len(v.fields) == 0
}

// Fields returns the error map as sent in API responses.
func (v *ValidationErrors) Fields() map[string][]string {
	out := make(map[string][]string, len(v.fields))
	for field, codes := range v.fields {
		out[field] = slices.Clone(codes)
	}
	return out
}

func (v *ValidationErrors) Error() string {
	parts := make([]string, 0, len(v.fields))
	for _, field := range sortedStringKeys(v.fields) {
		parts = append(parts, field+": "+strings.Join(v.fields[field], ", "))
	}
	return strings.Join(parts, "; ")
}

func isEmptyValue(value any) bool {
	switch v := value.(type) {
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	case bool:
		return !v
	default:
		return false
	}
}

func validateID(value any) (any, string) {
	var id int64
	switch v := value.(type) {
	case json.Number:
		parsed, err := v.Int64()
		if err != nil {
			return nil, "type"
		}
		id = parsed
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return nil, "type"
		}
		id = parsed
	default:
		return nil, "type"
	}
	if id >= 1 {
		return id, ""
	}
	return nil, "type"
}

// validateScalar dispatches to the validator registered for the field
// type (built-ins in field_*.go, custom types via RegisterFieldType).
func validateScalar(field *FieldDefinition, value any) (any, string) {
	definition, ok := lookupFieldType(field.FieldType)
	if !ok {
		return nil, "type"
	}
	return definition.Validate(field, value)
}

// validateInput is validateScalar for a value from an editor. A cleared input
// sends an empty text: for a type that cannot store one (email, date, select)
// that is no value, so the result is nil without an error.
func validateInput(field *FieldDefinition, value any) (any, string) {
	normalized, code := validateScalar(field, value)
	if code != "" && value == "" {
		return nil, ""
	}
	return normalized, code
}

// ValidateObjectData validates object data against a class definition and
// returns the normalized value to store (ARCHITECTURE.md §7).
//
// data must be a value decoded with json.Decoder.UseNumber. languages
// restricts the accepted keys of localized fields; an empty slice accepts
// any language key. Required fields are enforced: use this for the
// publish path.
func ValidateObjectData(definition ClassDefinition, data any, languages []string) (any, error) {
	return validateObjectData(definition, data, languages, true)
}

// ValidateDraftObjectData is ValidateObjectData without the required-field
// checks: drafts may be incomplete and are only checked for shape and
// field validity. Publishing runs ValidateObjectData, which enforces
// every required field (including a non-empty value somewhere for
// localized required fields).
func ValidateDraftObjectData(definition ClassDefinition, data any, languages []string) (any, error) {
	return validateObjectData(definition, data, languages, false)
}

func validateObjectData(definition ClassDefinition, data any, languages []string, enforceRequired bool) (any, error) {
	errs := &ValidationErrors{}

	source, ok := data.(map[string]any)
	if !ok {
		errs.Push("$", "type")
		return nil, errs
	}

	for _, key := range sortedStringKeys(source) {
		if definition.Field(key) == nil {
			errs.Push(key, "unknown_field")
		}
	}

	normalized := make(map[string]any, len(definition.Fields))
	for i := range definition.Fields {
		field := &definition.Fields[i]
		raw, present := source[field.Name]
		if !present || raw == nil {
			if enforceRequired && field.Required {
				errs.Push(field.Name, "required")
			}
			continue
		}

		if field.Localized {
			languagesMap, ok := raw.(map[string]any)
			if !ok {
				errs.Push(field.Name, "type")
				continue
			}
			languageValues := make(map[string]any, len(languagesMap))
			hasValue := false
			for _, language := range sortedStringKeys(languagesMap) {
				value := languagesMap[language]
				if len(languages) > 0 && !slices.Contains(languages, language) {
					errs.Push(field.Name, "unknown_language")
					continue
				}
				if value == nil {
					continue
				}
				normalizedValue, code := validateInput(field, value)
				if code != "" {
					errs.Push(field.Name, code)
					continue
				}
				if normalizedValue == nil {
					continue
				}
				if !isEmptyValue(normalizedValue) {
					hasValue = true
				}
				if enforceRequired {
					if code := field.ruleViolation(normalizedValue); code != "" {
						errs.Push(field.Name, code)
						continue
					}
				}
				languageValues[language] = normalizedValue
			}
			if len(languageValues) > 0 {
				if enforceRequired && field.Required && !hasValue {
					errs.Push(field.Name, "required")
				} else {
					normalized[field.Name] = languageValues
				}
			} else if enforceRequired && field.Required {
				errs.Push(field.Name, "required")
			}
			continue
		}

		normalizedValue, code := validateInput(field, raw)
		if code != "" {
			errs.Push(field.Name, code)
			continue
		}
		if normalizedValue == nil {
			if enforceRequired && field.Required {
				errs.Push(field.Name, "required")
			}
			continue
		}
		if enforceRequired && field.Required && isEmptyValue(normalizedValue) {
			errs.Push(field.Name, "required")
		} else if code := field.ruleViolation(normalizedValue); enforceRequired && code != "" {
			errs.Push(field.Name, code)
		} else {
			normalized[field.Name] = normalizedValue
		}
	}

	if errs.IsEmpty() {
		return normalized, nil
	}
	return nil, errs
}
