package semver

import "testing"

func TestTags(t *testing.T) {
	for tag, version := range map[string]string{
		"v1.202612.0":      "2026.12.0",
		"v1.202703.11":     "2027.3.11",
		"v1.202710.0-rc.1": "2027.10.0-rc.1",
		"v1.202612.1-0.20270104101112-485ed4b6ea0b": "2026.12.1-0.20270104101112-485ed4b6ea0b",
	} {
		if got := FromTag(tag); got != version {
			t.Errorf("FromTag(%q) = %q, want %q", tag, got, version)
		}
		if got := ToTag(version); got != tag {
			t.Errorf("ToTag(%q) = %q, want %q", version, got, tag)
		}
	}
	if got := FromTag("v1.0.0-rc.6"); got != "1.0.0-rc.6" {
		t.Errorf("old tag = %q", got)
	}
	for _, other := range []string{"v1.2.3", "upgrade", "main", ""} {
		if got := ToTag(other); got != other {
			t.Errorf("ToTag(%q) = %q", other, got)
		}
	}
}
