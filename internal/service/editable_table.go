package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/tonkago/tonkago/internal/core"
)

// validateTableEditable validates the complete persisted representation, without
// coercing or discarding unknown data.
func validateTableEditable(editable core.DocumentEditable) error {
	fail := func() error {
		return fmt.Errorf("%w: Tabelle %q enthält ungültige oder zu große Daten", core.ErrInvalid, editable.Name)
	}
	raw := normalizeEditableData(editable.Data)
	if len(raw) > 1024*1024 || !utf8.Valid(raw) {
		return fail()
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') || !dec.More() {
		return fail()
	}
	key, err := dec.Token()
	if err != nil || key != "data" {
		return fail()
	}
	var rows []json.RawMessage
	if err := dec.Decode(&rows); err != nil || rows == nil || len(rows) > 100 {
		return fail()
	}
	cols := -1
	for _, row := range rows {
		var cells []json.RawMessage
		if err := json.Unmarshal(row, &cells); err != nil || cells == nil || len(cells) == 0 || len(cells) > 100 {
			return fail()
		}
		if cols < 0 {
			cols = len(cells)
		} else if cols != len(cells) {
			return fail()
		}
		for _, rawCell := range cells {
			var cell string
			if bytes.Equal(bytes.TrimSpace(rawCell), []byte("null")) || !validTableUnicode(rawCell) || json.Unmarshal(rawCell, &cell) != nil || len(cell) > 4096 {
				return fail()
			}

		}
	}
	if dec.More() {
		return fail()
	}
	if tok, err = dec.Token(); err != nil || tok != json.Delim('}') {
		return fail()
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return fail()
	}
	// json.Valid also excludes trailing incomplete tokens.
	if !json.Valid(raw) {
		return fail()
	}
	return nil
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
