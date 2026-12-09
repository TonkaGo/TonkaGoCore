package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"unicode/utf8"
)

const tableEditableType = "core/table"

func parseTableData(raw []byte) ([][]string, error) {
	if len(raw) > 1024*1024 || !utf8.Valid(raw) || !json.Valid(raw) {
		return nil, fmt.Errorf("invalid table data")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') || !dec.More() {
		return nil, fmt.Errorf("invalid table object")
	}
	key, err := dec.Token()
	if err != nil || key != "data" {
		return nil, fmt.Errorf("invalid table field")
	}
	var rows []json.RawMessage
	if err := dec.Decode(&rows); err != nil || rows == nil || len(rows) > 100 || dec.More() {
		return nil, fmt.Errorf("invalid table rows")
	}
	if tok, err = dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, fmt.Errorf("invalid table object")
	}
	result := make([][]string, len(rows))
	cols := -1
	for i, rawRow := range rows {
		var cells []json.RawMessage
		if err := json.Unmarshal(rawRow, &cells); err != nil || cells == nil || len(cells) == 0 || len(cells) > 100 {
			return nil, fmt.Errorf("invalid table row")
		}
		if cols < 0 {
			cols = len(cells)
		} else if cols != len(cells) {
			return nil, fmt.Errorf("unequal table rows")
		}
		result[i] = make([]string, len(cells))
		for j, rawCell := range cells {
			if bytes.Equal(bytes.TrimSpace(rawCell), []byte("null")) || !validTableUnicode(rawCell) || json.Unmarshal(rawCell, &result[i][j]) != nil || len(result[i][j]) > 4096 {
				return nil, fmt.Errorf("invalid table cell")
			}

		}
	}
	return result, nil
}

func validTableUnicode(raw []byte) bool {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' || i+1 >= len(raw) {
			continue
		}
		i++
		if raw[i] != 'u' || i+4 >= len(raw) {
			continue
		}
		n, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if n >= 0xdc00 && n <= 0xdfff {
			return false
		}
		if n >= 0xd800 && n <= 0xdbff {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

// TableData returns a copy of the stored cells; missing tables are empty.
func (v *DocumentView) TableData(name string) ([][]string, error) {
	editable, exists := v.editables[name]
	if !exists {
		return [][]string{}, nil
	}
	if editable.Type != tableEditableType {
		return nil, fmt.Errorf("table %q: stored editable has type %q", name, editable.Type)
	}
	raw := editable.Data
	if len(raw) > 0 && raw[0] == '"' {
		var inner string
		if json.Unmarshal(raw, &inner) == nil {
			raw = []byte(inner)
		}
	}
	rows, err := parseTableData(raw)
	if err != nil {
		return nil, fmt.Errorf("table %q: %w", name, err)
	}
	return rows, nil
}

// TableEmpty follows ReferenceCMS's definition: no rows means empty.
func (v *DocumentView) TableEmpty(name string) (bool, error) {
	rows, err := v.TableData(name)
	return len(rows) == 0, err
}

func tableDefaults(value any) ([][]string, error) {
	if value == nil {
		return [][]string{}, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > 1024*1024 {
		return nil, fmt.Errorf("invalid table defaults")
	}
	var defaults struct {
		Rows *int              `json:"rows"`
		Cols *int              `json:"cols"`
		Data []json.RawMessage `json:"data"`
	}
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&defaults); err != nil {
		return nil, fmt.Errorf("invalid table defaults: %w", err)
	}
	height, width := len(defaults.Data), 0
	for _, row := range defaults.Data {
		var cells []json.RawMessage
		if json.Unmarshal(row, &cells) != nil || cells == nil {
			return nil, fmt.Errorf("invalid table defaults row")
		}
		if len(cells) > width {
			width = len(cells)
		}
	}
	if defaults.Rows != nil {
		if *defaults.Rows < height {
			return nil, fmt.Errorf("table defaults rows would discard data")
		}
		height = *defaults.Rows
	}
	if defaults.Cols != nil {
		if *defaults.Cols < width {
			return nil, fmt.Errorf("table defaults cols would discard data")
		}
		width = *defaults.Cols
	}
	if height < 0 || height > 100 || width < 0 || width > 100 || (height > 0 && width == 0) || (height == 0 && width > 0) {
		return nil, fmt.Errorf("invalid table defaults dimensions")
	}
	rows := make([][]string, height)
	for i := range rows {
		rows[i] = make([]string, width)
		if i >= len(defaults.Data) {
			continue
		}
		var cells []json.RawMessage
		_ = json.Unmarshal(defaults.Data[i], &cells)
		for j, cell := range cells {
			if bytes.Equal(bytes.TrimSpace(cell), []byte("null")) || json.Unmarshal(cell, &rows[i][j]) != nil || len(rows[i][j]) > 4096 {
				return nil, fmt.Errorf("invalid table default cell")
			}
		}
	}
	return rows, nil
}

// Table renders escaped cells; defaults are used only for an unset editable.
func (v *DocumentView) Table(name string, options ...Options) (template.HTML, error) {
	for _, option := range options {
		for key := range option {
			if key != "defaults" && key != "width" && key != "class" {
				return "", fmt.Errorf("table %q: unsupported option %q", name, key)
			}
		}
	}
	rows, err := v.TableData(name)
	if err != nil {
		return "", err
	}
	if _, exists := v.editables[name]; !exists {
		rows, err = tableDefaults(v.option(options, "defaults"))
		if err != nil {
			return "", fmt.Errorf("table %q: %w", name, err)
		}
	}
	encoded, err := json.Marshal(map[string]any{"data": rows})
	if err != nil || len(encoded) > 1024*1024 {
		return "", fmt.Errorf("table %q: data too large", name)
	}
	class := ""
	if raw := v.option(options, "class"); raw != nil {
		var ok bool
		class, ok = raw.(string)
		if !ok {
			return "", fmt.Errorf("table %q: class must be a string", name)
		}
	}
	width := 0
	if raw := v.option(options, "width"); raw != nil {
		b, marshalErr := json.Marshal(raw)
		if marshalErr != nil || json.Unmarshal(b, &width) != nil || width < 1 || width > 10000 {
			return "", fmt.Errorf("table %q: invalid width", name)
		}
	}
	var out strings.Builder
	if v.editmode {
		out.WriteString(`<div class="tonkago-editable-table ` + template.HTMLEscapeString(class) + `" data-tonkago-editable="` + template.HTMLEscapeString(name) + `" data-tonkago-type="` + tableEditableType + `" data-tonkago-data="` + template.HTMLEscapeString(string(encoded)) + `"`)
		if width > 0 {
			fmt.Fprintf(&out, ` style="width:%dpx;max-width:100%%"`, width)
		}
		out.WriteString(`>`)
	}
	if len(rows) > 0 {
		out.WriteString(`<table><tbody>`)
		for _, row := range rows {
			out.WriteString(`<tr>`)
			for _, cell := range row {
				out.WriteString(`<td>` + template.HTMLEscapeString(cell) + `</td>`)
			}
			out.WriteString(`</tr>`)
		}
		out.WriteString(`</tbody></table>`)
	}
	if v.editmode {
		out.WriteString(`</div>`)
	}
	return template.HTML(out.String()), nil
}
