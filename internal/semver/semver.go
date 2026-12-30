// Package semver compares the version strings TonkaGo uses for the core,
// the studio and the bundles: a MAJOR.MINOR.PATCH release, optionally with
// an "-alpha.N", "-beta.N" or "-rc.N" pre-release suffix (an optional
// leading "v" is ignored). It is intentionally small — just enough to
// decide whether an installed component meets a bundle's declared minimum.
package semver

import (
	"strconv"
	"strings"
)

// parsed is a version broken into its numeric release parts and an
// ordered pre-release ranking (release = highest).
type parsed struct {
	release [3]int
	// preRank is 3 for a final release, 0/1/2 for alpha/beta/rc; an
	// unknown suffix ranks below all of them (-1) so it never counts as
	// newer than a real pre-release.
	preRank int
	preNum  int
	ok      bool
}

var preRanks = map[string]int{"alpha": 0, "beta": 1, "rc": 2}

// Parse reads a version string. ok is false when it is not recognisable;
// callers treat an unparseable version as "unknown" and skip the check.
func Parse(v string) (parsed, bool) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return parsed{}, false
	}
	core, pre, hasPre := strings.Cut(v, "-")
	parts := strings.Split(core, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return parsed{}, false
	}
	out := parsed{preRank: 3, ok: true}
	for i := 0; i < 3; i++ {
		if i >= len(parts) {
			break
		}
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return parsed{}, false
		}
		out.release[i] = n
	}
	if hasPre {
		name, num, _ := strings.Cut(pre, ".")
		rank, known := preRanks[strings.ToLower(name)]
		if !known {
			rank = -1
		}
		out.preRank = rank
		if num != "" {
			if n, err := strconv.Atoi(num); err == nil {
				out.preNum = n
			}
		}
	}
	return out, true
}

// Compare returns -1 if a < b, 0 if equal, +1 if a > b. An unparseable
// side is reported as equal (0) so an unknown version never triggers a
// "too old" decision — AtLeast relies on this to fail open.
func Compare(a, b string) int {
	pa, okA := Parse(a)
	pb, okB := Parse(b)
	if !okA || !okB {
		return 0
	}
	for i := 0; i < 3; i++ {
		if pa.release[i] != pb.release[i] {
			return sign(pa.release[i] - pb.release[i])
		}
	}
	if pa.preRank != pb.preRank {
		return sign(pa.preRank - pb.preRank)
	}
	return sign(pa.preNum - pb.preNum)
}

// AtLeast reports whether have >= want. It fails open: when either side
// is empty or unparseable it returns true, so a missing declaration or an
// unreadable installed version never raises a false warning.
func AtLeast(have, want string) bool {
	if strings.TrimSpace(have) == "" || strings.TrimSpace(want) == "" {
		return true
	}
	if _, ok := Parse(have); !ok {
		return true
	}
	if _, ok := Parse(want); !ok {
		return true
	}
	return Compare(have, want) >= 0
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	default:
		return 0
	}
}
