package semver

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"v1.0.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"1.1.0", "1.0.9", 1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.0", "1.0.0-rc.1", 1}, // release beats pre-release
		{"1.0.0-rc.2", "1.0.0-rc.1", 1},
		{"1.0.0-rc.1", "1.0.0-beta.9", 1},
		{"1.0.0-beta.1", "1.0.0-alpha.9", 1},
		{"1.0.0-rc.1", "1.0.0-rc.10", -1},
		{"1.0", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
		if got := Compare(c.b, c.a); got != -c.want {
			t.Errorf("Compare(%q,%q)=%d want %d (reverse)", c.b, c.a, got, -c.want)
		}
	}
}

func TestAtLeast(t *testing.T) {
	yes := [][2]string{
		{"1.0.0-rc.9", "1.0.0-rc.8"},
		{"1.0.0", "1.0.0-rc.1"},
		{"2026.12.0", "1.0.0-rc.9"},
		{"2027.10.0", "2027.9.3"},
		{"1.2.0", "1.1.0"},
		{"1.0.0-rc.8", "1.0.0-rc.8"},
		{"", "1.0.0"},        // unknown installed → fail open
		{"1.0.0", ""},        // no requirement → ok
		{"garbage", "1.0.0"}, // unparseable installed → fail open
		{"1.0.0", "garbage"}, // unparseable requirement → fail open
	}
	for _, c := range yes {
		if !AtLeast(c[0], c[1]) {
			t.Errorf("AtLeast(%q,%q) = false, want true", c[0], c[1])
		}
	}
	no := [][2]string{
		{"1.0.0-rc.1", "1.0.0-rc.8"},
		{"1.0.0-rc.9", "1.0.0"},
		{"1.0.0", "1.1.0"},
		{"0.9.0", "1.0.0"},
	}
	for _, c := range no {
		if AtLeast(c[0], c[1]) {
			t.Errorf("AtLeast(%q,%q) = true, want false", c[0], c[1])
		}
	}
}
