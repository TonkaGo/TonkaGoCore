package service

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestScheduledBlockValidation(t *testing.T) {
	tests := []struct {
		name string
		data string
		want bool
	}{
		{name: "unbounded", data: `{"bricks":[{"type":"notice","data":{}}]}`},
		{name: "valid interval", data: `{"bricks":[{"visible_from":"2026-12-09T10:00:00Z","visible_until":"2026-12-09T11:00:00Z"}]}`},
		{name: "bad timestamp", data: `{"bricks":[{"visible_from":"tomorrow"}]}`, want: true},
		{name: "reversed interval", data: `{"bricks":[{"visible_from":"2026-12-09T12:00:00Z","visible_until":"2026-12-09T11:00:00Z"}]}`, want: true},
		{name: "non-string timestamp", data: `{"bricks":[{"visible_from":123}]}`, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			editable := core.DocumentEditable{Name: "areas:campaign", Type: "block", Data: json.RawMessage(test.data)}
			err := validateScheduledBlockEditable(editable)
			if (err != nil) != test.want {
				t.Fatalf("validation error = %v, want error %t", err, test.want)
			}
			if err != nil && !errors.Is(err, core.ErrInvalid) {
				t.Fatalf("validation error is not ErrInvalid: %v", err)
			}
		})
	}
}
