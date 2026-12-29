package service

// Mass CSV export of objects (editor-style): all objects
// matching the studio grid filter (class, search, folder,
// published state) with selectable columns, generated
// server-side through the rights-checked studio listing.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
)

const maxObjectExportRows = 100000

// maxObjectExportColumns caps the requested columns. Without this
// bound a request with millions of (possibly repeated) columns
// allocates one slice of that width per exported row, which can
// exhaust memory. Real exports select at most the class fields
// plus the few identity columns.
const maxObjectExportColumns = 512

var objectExportIdentityColumns = map[string]bool{
	"id": true, "key": true, "path": true, "class": true,
	"published": true, "created_at": true, "updated_at": true,
}

// ExportObjectsCSV renders the matching objects as CSV with the
// requested columns (identity columns plus class fields).
func (s *ObjectService) ExportObjectsCSV(ctx context.Context, access core.UserAccess, filter core.ObjectGridFilter, columns []string) (string, error) {
	if err := requireRight(access, core.ElementObject, "/", core.RightList); err != nil {
		return "", err
	}
	if len(columns) == 0 {
		return "", core.NewCodedError(400, "bad_request", "columns are required")
	}
	if len(columns) > maxObjectExportColumns {
		return "", core.NewCodedError(413, "too_large", fmt.Sprintf("More than %d columns requested", maxObjectExportColumns))
	}
	seenColumns := make(map[string]bool, len(columns))
	for _, column := range columns {
		if seenColumns[column] {
			return "", core.NewCodedError(400, "bad_request", fmt.Sprintf("Duplicate column %s", column))
		}
		seenColumns[column] = true
	}
	conditions, err := s.checkGridConditions(ctx, filter.ClassKey, filter.Conditions)
	if err != nil {
		return "", err
	}
	filter.Conditions = conditions
	if filter.ParentID > 0 {
		parent, err := s.objects.Get(ctx, filter.ParentID)
		if err != nil {
			return "", err
		}
		if parent == nil {
			return "", core.ErrNotFound
		}
		filter.ParentPath = parent.Path
	}
	if filter.ClassKey != "" {
		class, err := s.classes.GetByKey(ctx, filter.ClassKey)
		if err != nil {
			return "", err
		}
		if class == nil {
			return "", core.ErrNotFound
		}
		definition, err := ParsedDefinition(*class)
		if err != nil {
			return "", err
		}
		fieldNames := make(map[string]bool, len(definition.Fields))
		for _, field := range definition.Fields {
			fieldNames[field.Name] = true
		}
		for _, column := range columns {
			if !objectExportIdentityColumns[column] && !fieldNames[column] {
				return "", core.NewCodedError(400, "bad_request", fmt.Sprintf("Unknown column %s", column))
			}
		}
	}
	definitions := map[string]*fields.ClassDefinition{}
	exportDefinition := func(classKey string) (*fields.ClassDefinition, error) {
		if definition, ok := definitions[classKey]; ok {
			return definition, nil
		}
		var definition *fields.ClassDefinition
		if classKey != "" {
			class, err := s.classes.GetByKey(ctx, classKey)
			if err != nil {
				return nil, err
			}
			if class != nil {
				parsed, err := ParsedDefinition(*class)
				if err != nil {
					return nil, err
				}
				definition = &parsed
			}
		}
		definitions[classKey] = definition
		return definition, nil
	}
	buffer := &bytes.Buffer{}
	writer := csv.NewWriter(buffer)
	if err := writer.Write(columns); err != nil {
		return "", err
	}
	total := int64(0)
	for page := 1; ; page++ {
		filter.Page = page
		filter.PerPage = 100
		result, err := s.objects.ListForStudio(ctx, access, filter)
		if err != nil {
			return "", err
		}
		for _, item := range result.Items {
			total++
			if total > maxObjectExportRows {
				return "", core.NewCodedError(413, "too_large", "The export contains more than 100000 rows")
			}
			var data map[string]any
			_ = json.Unmarshal(item.Data, &data)
			// Stored password hashes never leave the server (as in
			// every other read path).
			definition, err := exportDefinition(item.ClassKey)
			if err != nil {
				return "", err
			}
			if definition == nil {
				data = nil
			} else {
				stripPasswordFields(*definition, data)
			}
			record := make([]string, len(columns))
			for i, column := range columns {
				record[i] = core.CSVText(exportColumnValue(item, data, column))
			}
			if err := writer.Write(record); err != nil {
				return "", err
			}
		}
		if result.Pages == 0 || page >= result.Pages || len(result.Items) == 0 {
			break
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

func exportColumnValue(item core.ObjectSummary, data map[string]any, column string) string {
	switch column {
	case "id":
		return strconv.FormatInt(item.ID, 10)
	case "key":
		return item.Key
	case "path":
		return item.Path
	case "class":
		return item.ClassKey
	case "published":
		return strconv.FormatBool(item.Published)
	case "created_at":
		return item.CreatedAt.Format(time.RFC3339)
	case "updated_at":
		return item.UpdatedAt.Format(time.RFC3339)
	}
	return exportFieldString(data[column])
}

func exportFieldString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return v.String()
	case map[string]any:
		if text, ok := v["de"].(string); ok && text != "" {
			return text
		}
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if text, ok := v[key].(string); ok && text != "" {
				return text
			}
		}
		encoded, _ := json.Marshal(v)
		return string(encoded)
	case []any:
		parts := make([]string, 0, len(v))
		for _, entry := range v {
			parts = append(parts, exportFieldString(entry))
		}
		return strings.Join(parts, "|")
	default:
		encoded, _ := json.Marshal(v)
		return string(encoded)
	}
}
