package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestValidateTableEditable(t *testing.T) {
	tests := []struct {
		data string
		ok   bool
	}{
		{`{"data":[]}`, true},
		{`{"data":[["a","<b>"],["💡",""]]}`, true},
		{`{"data":[["\ud83d\udca1"]]}`, true},
		{`{"data":[["\ud800"]]}`, false},
		{`{"data":[["\udc00"]]}`, false},
		{`{"data":null}`, false},
		{`{"data":[null]}`, false},
		{`{"data":[[]]}`, false},
		{`{"data":[["a"],["b","c"]]}`, false},
		{`{"data":[[null]]}`, false},
		{`{"data":[[42]]}`, false},
		{`{"data":[],"other":1}`, false},
		{`{"data":[],"data":[]}`, false},
		{`{"data":[] } garbage`, false},
		{`{"data":[["` + strings.Repeat("x", 4097) + `"]]}`, false},
		{`{"data":[[` + strings.Repeat(`"",`, 100) + `""]]}`, false},
	}
	for _, tt := range tests {
		err := validateTableEditable(core.DocumentEditable{Name: "test", Data: json.RawMessage(tt.data)})
		if (err == nil) != tt.ok || (err != nil && !errors.Is(err, core.ErrInvalid)) {
			t.Errorf("data %.100q: err=%v, want valid=%v", tt.data, err, tt.ok)
		}
	}
}
