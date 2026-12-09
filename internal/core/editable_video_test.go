package core

import (
	"encoding/json"
	"testing"
)

func TestVideoEditableAssetID(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
		bad  bool
	}{
		{name: "empty bytes"},
		{name: "null", raw: `null`},
		{name: "empty encoded value", raw: `""`},
		{name: "empty object value", raw: `{"asset_id":""}`},
		{name: "null object value", raw: `{"asset_id":null}`},
		{name: "object", raw: `{"asset_id":"42"}`, want: "42"},
		{name: "encoded object", raw: `"{\"asset_id\":\"42\"}"`, want: "42"},
		{name: "missing field", raw: `{}`, bad: true},
		{name: "extra field", raw: `{"asset_id":"42","url":"https://example.test/video"}`, bad: true},
		{name: "number ID", raw: `{"asset_id":42}`, bad: true},
		{name: "noncanonical ID", raw: `{"asset_id":"042"}`, bad: true},
		{name: "nonpositive ID", raw: `{"asset_id":"0"}`, bad: true},
		{name: "overflow ID", raw: `{"asset_id":"9223372036854775808"}`, bad: true},
		{name: "invalid JSON", raw: `{"asset_id":`, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var raw json.RawMessage
			if tt.raw != "" {
				raw = json.RawMessage(tt.raw)
			}
			got, err := VideoEditableAssetID(raw)
			if (err != nil) != tt.bad {
				t.Fatalf("VideoEditableAssetID(%q) error = %v, want error %v", tt.raw, err, tt.bad)
			}
			if err == nil && got != tt.want {
				t.Fatalf("VideoEditableAssetID(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
