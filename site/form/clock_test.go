package form

import (
	"net/url"
	"strings"
	"testing"
)

func TestLocalClockFields(t *testing.T) {
	d := New("booking").Time("start", Required()).DateTimeLocal("meeting", Required())
	for _, tc := range []struct {
		field, kind, valid string
		invalid            []string
	}{
		{"start", "time", "23:59", []string{"24:00", "8:30", "10:60", "01:30:00", ""}},
		{"meeting", "datetime-local", "2028-02-29T12:30", []string{"2027-02-29T12:30", "2028-02-29T24:00", "2028-02-29T12:30Z", "0000-01-01T00:00", ""}},
	} {
		if !strings.Contains(string(d.RenderField(tc.field, RenderState{})), `type="`+tc.kind+`"`) {
			t.Fatal(tc.kind)
		}
		for _, v := range append(tc.invalid, tc.valid) {
			got := d.Validate(Input{Values: url.Values{tc.field: {v}}})
			if (got.Errors[tc.field] == "") != (v == tc.valid) {
				t.Errorf("%s %q: %v", tc.field, v, got.Errors)
			}
		}
	}
}
