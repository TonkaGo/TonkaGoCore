package service

import (
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestValidateNumericDateEditable(t *testing.T) {
	tests := []struct {
		kind, data string
		valid      bool
	}{
		{EditableTypeNumeric, `{"value":0}`, true},
		{EditableTypeNumeric, `"{\"value\":0}"`, true},
		{EditableTypeNumeric, `{"value":-1.25}`, true},
		{EditableTypeNumeric, `{"value":null}`, true},
		{EditableTypeNumeric, `{"value":"0"}`, false},
		{EditableTypeNumeric, `{"value":1e9999}`, false},
		{EditableTypeNumeric, `{}`, false},
		{EditableTypeNumeric, `{"value":0,"minValue":0}`, false},
		{EditableTypeNumeric, `null`, false},
		{EditableTypeDate, `{"value":null}`, true},
		{EditableTypeDate, `{"value":"2024-02-29"}`, true},
		{EditableTypeDate, `"{\"value\":\"2024-02-29\"}"`, true},
		{EditableTypeDate, `{"value":"2023-02-29"}`, false},
		{EditableTypeDate, `{"value":"0000-01-01"}`, false},
		{EditableTypeDate, `{"value":"2024-2-29"}`, false},
		{EditableTypeDate, `{"value":0}`, false},
		{"plugin", `{"value":"anything"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.kind+"_"+tt.data, func(t *testing.T) {
			err := ValidateNumericDateEditable(core.DocumentEditable{Name: "test", Type: tt.kind, Data: []byte(tt.data)})
			if (err == nil) != tt.valid || (err != nil && !errors.Is(err, core.ErrInvalid)) {
				t.Fatalf("got %v, valid %t", err, tt.valid)
			}
		})
	}
}
