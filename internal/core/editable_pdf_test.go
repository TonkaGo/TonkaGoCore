package core

import (
	"encoding/json"
	"testing"
)

func TestPDFEditableAssetID(t *testing.T) {
	for _, test := range []struct {
		raw   string
		id    string
		valid bool
	}{
		{`{"asset_id":""}`, "", true},
		{`{"asset_id":"123"}`, "123", true},
		{`"{\"asset_id\":\"123\"}"`, "123", true},
		{`{"asset_id":null}`, "", false},
		{`{"asset_id":1}`, "", false},
		{`{"asset_id":"01"}`, "", false},
		{`{"asset_id":"-1"}`, "", false},
		{`{"asset_id":"9223372036854775808"}`, "", false},
		{`{"asset_id":"1","extra":true}`, "", false},
		{`{}`, "", false},
	} {
		id, err := PDFEditableAssetID(json.RawMessage(test.raw))
		if (err == nil) != test.valid || id != test.id {
			t.Errorf("%s: id=%q err=%v", test.raw, id, err)
		}
	}
}
