package service

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestValidateMultiselectEditable(t *testing.T) {
	tests := []struct {
		data string
		ok   bool
	}{
		{`{"values":[]}`, true},
		{`{"values":["b","a","","b"]}`, true},
		{`"{\"values\":[\"b\",\"a\"]}"`, true},
		{`{}`, false},
		{`null`, false},
		{`{"values":null}`, false},
		{`{"values":"a"}`, false},
		{`{"values":[null]}`, false},
		{`{"values":[1]}`, false},
		{`{"values":`, false},
	}

	for _, tt := range tests {
		t.Run(tt.data, func(t *testing.T) {
			err := ValidateMultiselectEditable(core.DocumentEditable{Name: "categories", Type: "core/multiselect", Data: json.RawMessage(tt.data)})
			if (err == nil) != tt.ok || (err != nil && !errors.Is(err, core.ErrInvalid)) {
				t.Fatalf("validation error = %v; want valid %v", err, tt.ok)
			}
		})
	}
}

func TestDocumentEditableMultiselectValidation(t *testing.T) {
	rows := []core.DocumentEditable{
		{Name: "custom", Type: "multiselect", Data: json.RawMessage(`{"value":7}`)},
		{Name: "selection", Type: "core/multiselect", Data: json.RawMessage(`{"values":["a"]}`)},
	}
	if err := validateDocumentEditables(rows); err != nil {
		t.Fatal(err)
	}
	rows[1].Data = json.RawMessage(`{"values":[42]}`)
	if err := validateDocumentEditables(rows); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("invalid multiselect: %v", err)
	}
}
