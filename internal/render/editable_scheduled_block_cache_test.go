package render

import (
	"encoding/json"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestHasScheduledBlocks(t *testing.T) {
	for _, test := range []struct {
		name string
		row  core.DocumentEditable
		want bool
	}{
		{
			name: "timed block",
			row:  core.DocumentEditable{Type: "block", Data: json.RawMessage(`{"bricks":[{"visible_from":"2026-12-09T10:00:00Z"}]}`)},
			want: true,
		},
		{
			name: "untimed block",
			row:  core.DocumentEditable{Type: "block", Data: json.RawMessage(`{"bricks":[{"type":"notice","data":{}}]}`)},
		},
		{
			name: "other editable",
			row:  core.DocumentEditable{Type: "core/snippet", Data: json.RawMessage(`{"visible_from":"2026-12-09T10:00:00Z"}`)},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := HasScheduledBlocks([]core.DocumentEditable{test.row}); got != test.want {
				t.Fatalf("HasScheduledBlocks = %t, want %t", got, test.want)
			}
		})
	}
}
