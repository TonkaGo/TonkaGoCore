package service

// CSV bulk import for objects (editor-style): one class per
// import; every row runs through the regular validated create
// path (rights, hooks, relations, versioning), so imported
// objects are indistinguishable from studio-created ones.
// Columns: key (required), parent_path (optional), published
// (optional true/false), then class field names; localized
// fields use "name.<lang>" columns. Empty cells omit the value
// (inheritance still applies). number/checkbox cells are
// coerced to their field types; multiselect splits on "|".

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

// maxObjectImportRows caps one import job.
const maxObjectImportRows = 5000

// maxObjectImportColumns caps the header width. It bounds the
// header×row work of the parser before any class or rights check,
// so a crafted file (for example millions of commas in the header
// plus many short rows) cannot cost quadratic time. Real imports
// have one column per class field plus a few fixed columns.
const maxObjectImportColumns = 512

// ObjectImportRow is one parsed CSV record.
type ObjectImportRow struct {
	Key        string
	ParentPath string
	Published  bool
	Data       map[string]any
	IDRaw      string
	ID         *int64
}

// ObjectImportResult reports the outcome of one row.
type ObjectImportResult struct {
	Row    int    `json:"row"`
	Key    string `json:"key"`
	ID     int64  `json:"id,omitempty"`
	Action string `json:"action,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ParseObjectImportCSV parses import content (comma or semicolon
// delimited, UTF-8 with optional BOM). Values stay strings here;
// ImportObjects coerces them by field type.
func ParseObjectImportCSV(content []byte) ([]ObjectImportRow, error) {
	text := strings.TrimPrefix(string(content), "\ufeff")
	firstLine := text
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		firstLine = text[:idx]
	}
	delimiter := ','
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		delimiter = ';'
	}
	reader := csv.NewReader(bytes.NewReader([]byte(text)))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%w: Invalid CSV: %s", core.ErrInvalid, err)
	}
	records = dropEmptyRecords(records)
	if len(records) == 0 {
		return nil, fmt.Errorf("%w: The CSV file is empty", core.ErrInvalid)
	}
	if len(records)-1 > maxObjectImportRows {
		return nil, core.NewCodedError(413, "too_large", fmt.Sprintf("The import file has more than %d rows.", maxObjectImportRows))
	}
	if len(records[0]) > maxObjectImportColumns {
		return nil, core.NewCodedError(413, "too_large", fmt.Sprintf("The import file has more than %d columns.", maxObjectImportColumns))
	}
	header := make([]string, len(records[0]))
	for i, name := range records[0] {
		header[i] = strings.ToLower(strings.TrimSpace(name))
	}
	keyColumn := columnIndex(header, "key")
	if keyColumn < 0 && columnIndex(header, "id") < 0 {
		return nil, fmt.Errorf("%w: The \"key\" column is missing", core.ErrInvalid)
	}
	rows := make([]ObjectImportRow, 0, len(records)-1)
	for _, record := range records[1:] {
		row := ObjectImportRow{Data: map[string]any{}}
		for columnIdx, column := range header {
			value := ""
			if columnIdx < len(record) {
				// The export protects texts that a spreadsheet would run.
				value = core.CSVValue(strings.TrimSpace(record[columnIdx]))
			}
			switch column {
			case "key":
				row.Key = value
			case "id":
				row.IDRaw = value
			case "parent_path":
				row.ParentPath = value
			case "published":
				row.Published = parseImportBool(value)
			default:
				if value == "" || column == "" {
					continue
				}
				if name, lang, ok := strings.Cut(column, "."); ok && name != "" && lang != "" && !strings.Contains(lang, ".") {
					localized, _ := row.Data[name].(map[string]any)
					if localized == nil {
						localized = map[string]any{}
					}
					localized[lang] = value
					row.Data[name] = localized
				} else {
					row.Data[column] = value
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// ImportObjects creates one object per row through the regular
// validated create path; per-row failures are reported in the
// results instead of aborting the import.
func (s *ObjectService) ImportObjects(ctx context.Context, access core.UserAccess, userID int64, classKey string, parentID *int64, rows []ObjectImportRow) ([]ObjectImportResult, error) {
	classKey = strings.ToLower(strings.TrimSpace(classKey))
	if classKey == "" {
		return nil, fmt.Errorf("%w: class is missing", core.ErrInvalid)
	}
	if len(rows) > maxObjectImportRows {
		return nil, core.NewCodedError(413, "too_large", fmt.Sprintf("The import file has more than %d rows.", maxObjectImportRows))
	}
	class, err := s.classes.GetByKey(ctx, classKey)
	if err != nil {
		return nil, err
	}
	if class == nil {
		return nil, fmt.Errorf("%w: Class %s not found", core.ErrNotFound, classKey)
	}
	definition, err := fields.ParseClassDefinition(decodeWithNumbers(class.Definition))
	if err != nil {
		return nil, err
	}
	fieldTypes := make(map[string]fields.FieldType, len(definition.Fields))
	for _, field := range definition.Fields {
		fieldTypes[field.Name] = field.FieldType
	}
	results := make([]ObjectImportResult, 0, len(rows))
	uid := userID
	for index, row := range rows {
		result := ObjectImportResult{Row: index + 2, Key: row.Key}
		if row.IDRaw != "" {
			parsedID, parseErr := strconv.ParseInt(strings.TrimSpace(row.IDRaw), 10, 64)
			if parseErr != nil || parsedID < 1 {
				result.Error = fmt.Sprintf("invalid id %q", row.IDRaw)
				results = append(results, result)
				continue
			}
			row.ID = &parsedID
		}
		if row.ID != nil {
			existing, getErr := s.objects.Get(ctx, *row.ID)
			if getErr != nil {
				result.Error = getErr.Error()
				results = append(results, result)
				continue
			}
			// An object outside the caller's view rights looks like a
			// missing one: neither its key nor its class may leak.
			if existing == nil || !access.Allows(core.ElementObject, existing.Path, core.RightView) {
				result.Error = "Object not found"
				results = append(results, result)
				continue
			}
			if existing.ClassID == nil {
				result.Error = "Object is not a class object"
				results = append(results, result)
				continue
			}
			existingClass, classErr := s.classes.Get(ctx, *existing.ClassID)
			if classErr != nil {
				result.Error = classErr.Error()
				results = append(results, result)
				continue
			}
			if existingClass == nil || existingClass.Key != classKey {
				result.Error = fmt.Sprintf("Object does not belong to class %s", classKey)
				results = append(results, result)
				continue
			}
			result.Key = existing.Key
			patchedResult, patchErr := s.Patch(ctx, access, userID, *row.ID, coerceImportData(row.Data, fieldTypes), -1)
			if patchErr != nil {
				result.Error = patchErr.Error()
				results = append(results, result)
				continue
			}
			result.ID = *row.ID
			result.Action = "updated"
			if row.Published {
				if _, publishErr := s.Publish(ctx, access, userID, *row.ID, patchedResult.Version); publishErr != nil {
					result.Error = "publish: " + publishErr.Error()
				}
			}
			results = append(results, result)
			continue
		}
		rowParentID := parentID
		if row.ParentPath != "" {
			parent, parentErr := s.objects.GetByPath(ctx, row.ParentPath)
			if parentErr != nil {
				result.Error = parentErr.Error()
				results = append(results, result)
				continue
			}
			if parent == nil || !access.Allows(core.ElementObject, parent.Path, core.RightView) {
				result.Error = fmt.Sprintf("Parent path %s not found", row.ParentPath)
				results = append(results, result)
				continue
			}
			rowParentID = &parent.ID
		}
		created, createErr := s.createObject(ctx, access, &uid, rowParentID, row.Key, classKey, coerceImportData(row.Data, fieldTypes), 0)
		if createErr != nil {
			result.Error = createErr.Error()
			results = append(results, result)
			continue
		}
		result.ID = created.ID
		result.Action = "created"
		if row.Published {
			if _, publishErr := s.Publish(ctx, access, userID, created.ID, 1); publishErr != nil {
				result.Error = "publish: " + publishErr.Error()
			}
		}
		results = append(results, result)
	}
	return results, nil
}

// coerceImportData converts CSV strings to the shapes the field
// validators expect (numbers, booleans, multiselect lists),
// recursively for localized values.
func coerceImportData(data map[string]any, fieldTypes map[string]fields.FieldType) map[string]any {
	result := make(map[string]any, len(data))
	for name, value := range data {
		fieldType := fieldTypes[name]
		if localized, ok := value.(map[string]any); ok {
			converted := make(map[string]any, len(localized))
			for lang, leaf := range localized {
				converted[lang] = coerceImportValue(fieldType, leaf)
			}
			result[name] = converted
			continue
		}
		result[name] = coerceImportValue(fieldType, value)
	}
	return result
}

func coerceImportValue(fieldType fields.FieldType, value any) any {
	text, ok := value.(string)
	if !ok {
		return value
	}
	switch fieldType {
	case fields.FieldNumber:
		if number, err := strconv.ParseFloat(text, 64); err == nil {
			return json.Number(strconv.FormatFloat(number, 'f', -1, 64))
		}
	case fields.FieldCheckbox:
		normalized := strings.ToLower(text)
		if normalized == "true" || normalized == "1" || normalized == "yes" || normalized == "ja" || normalized == "on" {
			return true
		}
		if normalized == "false" || normalized == "0" || normalized == "no" || normalized == "nein" || normalized == "off" {
			return false
		}
	case fields.FieldMultiselect:
		parts := []any{}
		for _, part := range strings.Split(text, "|") {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
		return parts
	}
	return value
}

func parseImportBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "ja", "on":
		return true
	}
	return false
}

func dropEmptyRecords(records [][]string) [][]string {
	result := records[:0]
	for _, record := range records {
		empty := true
		for _, cell := range record {
			if strings.TrimSpace(cell) != "" {
				empty = false
				break
			}
		}
		if !empty {
			result = append(result, record)
		}
	}
	return result
}

func columnIndex(header []string, name string) int {
	for i, column := range header {
		if column == name {
			return i
		}
	}
	return -1
}
