package service

import (
	"encoding/json"
	"testing"
)

func TestFocusFromMetadata(t *testing.T) {
	for _, tt := range []struct {
		input string
		x, y  float64
	}{
		{input: `{}`, x: 50, y: 50},
		{input: `{"description":"test"}`, x: 50, y: 50},
		{input: `{"focus_x":0,"focus_y":0}`, x: 0, y: 0},
		{input: `{"focus_x":25}`, x: 25, y: 50},
	} {
		x, y := focusFromMetadata(json.RawMessage(tt.input))
		if x != tt.x || y != tt.y {
			t.Errorf("%s: got %g,%g; want %g,%g", tt.input, x, y, tt.x, tt.y)
		}
	}
}
