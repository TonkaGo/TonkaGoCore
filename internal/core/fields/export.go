package fields

// IsClassName reports whether raw is a valid class name (identifier with a
// leading ASCII letter). Exported for services that validate names before
// touching the database.
func IsClassName(raw string) bool {
	return isClassName(raw)
}

// IsIdentifier reports whether raw is [A-Za-z_][A-Za-z0-9_]*. Exported for
// services validating keys and names.
func IsIdentifier(raw string) bool {
	return isIdentifier(raw)
}
