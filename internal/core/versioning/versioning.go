// Package versioning implements the pure building blocks of the version
// system (ARCHITECTURE.md §5.7): canonical JSON with a content hash,
// field-wise diffs and the cleanup rule. It performs no I/O.
package versioning

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Version is one row of the versions history as used by services.
type Version struct {
	ID            int64
	ElementType   core.ElementType
	ElementID     int64
	Number        int
	Kind          string
	UserID        *int64
	ActorKind     *string
	Note          *string
	RestoredFrom  *int
	SchemaVersion int
	ContentHash   string
	Snapshot      json.RawMessage
	Pinned        bool
	CreatedAt     time.Time
}

// Draft is an autosave draft; exactly one exists per element and user and
// it is not part of the version history.
type Draft struct {
	ElementType core.ElementType
	ElementID   int64
	UserID      int64
	BaseVersion *int
	Snapshot    json.RawMessage
	UpdatedAt   time.Time
}

// VersionedElement names one element that has versions; the cleanup job
// iterates them.
type VersionedElement struct {
	ElementType core.ElementType
	ElementID   int64
}

// Snapshot format of the first versioning release; bump when the snapshot
// shape changes and add a read path for older versions.
const SchemaVersion = 1

// ErrUnsupportedValue reports a value that cannot be canonicalized.
var ErrUnsupportedValue = errors.New("unsupported value for canonical JSON")

// CanonicalJSON serializes a decoded JSON value canonically: keys are
// sorted, numbers are normalized (integral values without a decimal point,
// otherwise the shortest representation) and the output is compact. The
// input must come from a decoder configured with json.Decoder.UseNumber.
func CanonicalJSON(value any) ([]byte, error) {
	var out strings.Builder
	if err := appendCanonical(&out, value); err != nil {
		return nil, err
	}
	return []byte(out.String()), nil
}

// ContentHash is the SHA-256 hex digest of the canonical serialization.
func ContentHash(value any) (string, error) {
	canonical, err := CanonicalJSON(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func appendCanonical(out *strings.Builder, value any) error {
	switch typed := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		if typed {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case string:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Errorf("encode string: %w", err)
		}
		out.Write(encoded)
	case json.Number:
		normalized, err := normalizeNumber(string(typed))
		if err != nil {
			return fmt.Errorf("normalize number %s: %w", typed, err)
		}
		out.WriteString(normalized)
	case int64:
		// Normalized ids and integers produced by the field validators.
		out.WriteString(strconv.FormatInt(typed, 10))
	case float64:
		// Normalized decimal numbers produced by the field validators.
		out.WriteString(canonicalFloat(typed))
	case []any:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			if err := appendCanonical(out, item); err != nil {
				return err
			}
		}
		out.WriteByte(']')
	case map[string]any:
		out.WriteByte('{')
		for index, key := range sortedKeys(typed) {
			if index > 0 {
				out.WriteByte(',')
			}
			encodedKey, err := json.Marshal(key)
			if err != nil {
				return fmt.Errorf("encode key: %w", err)
			}
			out.Write(encodedKey)
			out.WriteByte(':')
			if err := appendCanonical(out, typed[key]); err != nil {
				return err
			}
		}
		out.WriteByte('}')
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedValue, value)
	}
	return nil
}

// normalizeNumber turns "1.0" into "1" and keeps the shortest form of
// every other number (the canonical number handling).
func normalizeNumber(raw string) (string, error) {
	if parsed, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return strconv.FormatInt(parsed, 10), nil
	}
	// Exact rational canonicalization: distinct integers beyond int64
	// (including exponent forms like 1e25) must not collide through
	// float64 rounding.
	if rat, ok := new(big.Rat).SetString(raw); ok {
		if rat.IsInt() {
			return rat.Num().String(), nil
		}
		parsed, _ := rat.Float64()
		return canonicalFloat(parsed), nil
	}
	parsed, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return "", err
	}
	return canonicalFloat(parsed), nil
}

// canonicalFloat encodes a float canonically: integral values without a
// decimal point, otherwise the shortest representation.
func canonicalFloat(parsed float64) string {
	if parsed == float64(int64(parsed)) && parsed > -1e15 && parsed < 1e15 {
		return strconv.FormatInt(int64(parsed), 10)
	}
	return strconv.FormatFloat(parsed, 'g', -1, 64)
}

// DiffKind describes how a field changed between two snapshots.
type DiffKind string

const (
	DiffAdded   DiffKind = "added"
	DiffRemoved DiffKind = "removed"
	DiffChanged DiffKind = "changed"
)

// DiffEntry is one field-level difference.
type DiffEntry struct {
	Field string
	Kind  DiffKind
	Old   any
	New   any
}

// Equal reports deep equality of two decoded JSON values by comparing
// their canonical serializations.
func Equal(left, right any) bool {
	leftHash, leftErr := ContentHash(left)
	rightHash, rightErr := ContentHash(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return leftHash == rightHash
}

// Diff compares two object snapshots field by field (ARCHITECTURE.md
// §5.7, rule 7). Values are compared canonically; nested structures count
// as one changed field. The result is sorted by field name.
func Diff(old, new map[string]any) []DiffEntry {
	var entries []DiffEntry
	for _, field := range unionSortedKeys(old, new) {
		oldValue, inOld := old[field]
		newValue, inNew := new[field]
		switch {
		case !inOld:
			entries = append(entries, DiffEntry{Field: field, Kind: DiffAdded, New: newValue})
		case !inNew:
			entries = append(entries, DiffEntry{Field: field, Kind: DiffRemoved, Old: oldValue})
		case !Equal(oldValue, newValue):
			entries = append(entries, DiffEntry{Field: field, Kind: DiffChanged, Old: oldValue, New: newValue})
		}
	}
	return entries
}

// VersionKind values used in the versions table.
const (
	KindSave      = "save"
	KindPublish   = "publish"
	KindUnpublish = "unpublish"
)

// VersionMeta is the information the cleanup rule needs about one version.
type VersionMeta struct {
	Number      int
	Kind        string
	Pinned      bool
	CreatedAt   time.Time
	ContentHash string
}

// SelectCleanupCandidates returns the version numbers that the cleanup job
// may delete (ARCHITECTURE.md §5.7, rule 9): a version is deletable only
// if it is not among the newest keepSteps versions, not younger than
// keepDays, not pinned, and not the newest publish version. keepSteps is
// clamped to at least 1 so the newest version is never deleted.
func SelectCleanupCandidates(versions []VersionMeta, keepSteps, keepDays int, now time.Time) []int {
	if len(versions) == 0 {
		return nil
	}
	if keepSteps < 1 {
		keepSteps = 1
	}

	// Newest publish version (highest number with kind publish).
	newestPublish := -1
	for _, version := range versions {
		if version.Kind == KindPublish && version.Number > newestPublish {
			newestPublish = version.Number
		}
	}

	// Newest keepSteps versions are kept.
	ordered := make([]VersionMeta, len(versions))
	copy(ordered, versions)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Number > ordered[j].Number })
	keepBySteps := make(map[int]bool, keepSteps)
	for index, version := range ordered {
		if index < keepSteps {
			keepBySteps[version.Number] = true
		}
	}

	cutoff := now.AddDate(0, 0, -keepDays)
	var candidates []int
	for _, version := range ordered {
		if keepBySteps[version.Number] {
			continue
		}
		if version.Pinned {
			continue
		}
		if version.Number == newestPublish {
			continue
		}
		if version.CreatedAt.After(cutoff) {
			continue
		}
		candidates = append(candidates, version.Number)
	}
	return candidates
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func unionSortedKeys[V any](left, right map[string]V) []string {
	seen := make(map[string]bool)
	keys := make([]string, 0, len(left)+len(right))
	for key := range left {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	for key := range right {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}
