package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// DefaultLimit is the default page size for object queries.
const DefaultLimit uint32 = 50

// MaxLimit is the hard upper bound for object queries (ARCHITECTURE.md §14).
const MaxLimit uint32 = 500

// QueryError kinds (machine-readable, see Error() for the messages).
const (
	QueryKindInvalidField    = "invalid_field"
	QueryKindUnknownOperator = "unknown_operator"
	QueryKindInvalidFilter   = "invalid_filter"
	QueryKindInvalidOrder    = "invalid_order"
	QueryKindInvalidPath     = "invalid_path"
)

// QueryError reports a problem while building an object query.
type QueryError struct {
	Kind   string
	Field  string
	Reason string
	Value  string
}

func (e *QueryError) Error() string {
	switch e.Kind {
	case QueryKindInvalidField:
		return "invalid field path: " + e.Value
	case QueryKindUnknownOperator:
		return "unknown filter operator: " + e.Value
	case QueryKindInvalidFilter:
		return fmt.Sprintf("invalid filter for '%s': %s", e.Field, e.Reason)
	case QueryKindInvalidOrder:
		return "invalid order: " + e.Value
	case QueryKindInvalidPath:
		return "invalid path prefix: " + e.Value
	default:
		return "query error: " + e.Kind
	}
}

// FilterOp is a comparison operator available in filters.
type FilterOp uint8

const (
	OpEq FilterOp = iota
	OpNe
	OpGt
	OpGte
	OpLt
	OpLte
	OpIn
	OpContains
	OpExists
)

// ParseFilterOp parses an operator from its $-prefixed JSON name.
func ParseFilterOp(raw string) (FilterOp, error) {
	switch raw {
	case "$eq":
		return OpEq, nil
	case "$ne":
		return OpNe, nil
	case "$gt":
		return OpGt, nil
	case "$gte":
		return OpGte, nil
	case "$lt":
		return OpLt, nil
	case "$lte":
		return OpLte, nil
	case "$in":
		return OpIn, nil
	case "$contains":
		return OpContains, nil
	case "$exists":
		return OpExists, nil
	default:
		return 0, &QueryError{Kind: QueryKindUnknownOperator, Value: raw}
	}
}

// String returns the $-prefixed JSON name of this operator.
func (op FilterOp) String() string {
	switch op {
	case OpEq:
		return "$eq"
	case OpNe:
		return "$ne"
	case OpGt:
		return "$gt"
	case OpGte:
		return "$gte"
	case OpLt:
		return "$lt"
	case OpLte:
		return "$lte"
	case OpIn:
		return "$in"
	case OpContains:
		return "$contains"
	case OpExists:
		return "$exists"
	default:
		return "$unknown"
	}
}

type valueKind uint8

const (
	valueStr valueKind = iota
	valueNumber
	valueBool
	valueList
	valueNull
)

// FilterValue is a scalar value used in filters.
type FilterValue struct {
	kind   valueKind
	Str    string
	Number float64
	Bool   bool
	List   []FilterValue
}

func FilterStr(text string) FilterValue {
	return FilterValue{kind: valueStr, Str: text}
}

func FilterNumber(number float64) FilterValue {
	return FilterValue{kind: valueNumber, Number: number}
}

func FilterBool(flag bool) FilterValue {
	return FilterValue{kind: valueBool, Bool: flag}
}

func FilterList(items []FilterValue) FilterValue {
	return FilterValue{kind: valueList, List: items}
}

// FilterNull is the null filter value.
var FilterNull = FilterValue{kind: valueNull}

// FilterValueFromJSON builds a filter value from JSON (scalars and flat
// arrays only). The input must be a value decoded with
// json.Decoder.UseNumber.
func FilterValueFromJSON(value any) (FilterValue, error) {
	switch v := value.(type) {
	case string:
		return FilterStr(v), nil
	case json.Number:
		number, err := v.Float64()
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			number = math.NaN()
		}
		return FilterNumber(number), nil
	case float64:
		return FilterNumber(v), nil
	case bool:
		return FilterBool(v), nil
	case nil:
		return FilterNull, nil
	case []any:
		items := make([]FilterValue, 0, len(v))
		for _, item := range v {
			filterValue, err := FilterValueFromJSON(item)
			if err != nil {
				return FilterValue{}, err
			}
			items = append(items, filterValue)
		}
		return FilterList(items), nil
	default:
		return FilterValue{}, &QueryError{
			Kind:   QueryKindInvalidFilter,
			Reason: "nested objects are not supported, use dotted field paths",
		}
	}
}

// IsScalar reports whether this value can be compared with ordering
// operators.
func (v FilterValue) IsScalar() bool {
	return v.kind != valueList
}

// Equal reports deep equality with another filter value.
func (v FilterValue) Equal(other FilterValue) bool {
	if v.kind != other.kind {
		return false
	}
	switch v.kind {
	case valueStr:
		return v.Str == other.Str
	case valueNumber:
		return v.Number == other.Number
	case valueBool:
		return v.Bool == other.Bool
	case valueNull:
		return true
	case valueList:
		if len(v.List) != len(other.List) {
			return false
		}
		for i := range v.List {
			if !v.List[i].Equal(other.List[i]) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// String returns a debug representation of the value.
func (v FilterValue) String() string {
	switch v.kind {
	case valueStr:
		return strconv.Quote(v.Str)
	case valueNumber:
		return fmt.Sprintf("%v", v.Number)
	case valueBool:
		return fmt.Sprintf("%v", v.Bool)
	case valueList:
		parts := make([]string, 0, len(v.List))
		for _, item := range v.List {
			parts = append(parts, item.String())
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case valueNull:
		return "null"
	default:
		return "unknown"
	}
}

// ObjectFilter is one condition of an object query.
type ObjectFilter struct {
	// Field is a dotted field path, e.g. "title" or "title.de".
	Field string
	Op    FilterOp
	Value FilterValue
}

// SortOrder is the sort direction of an order clause.
type SortOrder uint8

const (
	SortAsc SortOrder = iota
	SortDesc
)

// OrderClause is one order clause of an object query.
type OrderClause struct {
	Field     string
	Direction SortOrder
}

// ObjectQuery is a complete, validated object query.
type ObjectQuery struct {
	// ClassName restricts the query to objects of one class; nil queries
	// objects of any class.
	ClassName *string
	// PathPrefix restricts the query to objects at or below this path.
	PathPrefix     *string
	Filters        []ObjectFilter
	Order          []OrderClause
	Limit          uint32
	Offset         uint32
	PublishedOnly  bool
	IncludeFolders bool
}

func newObjectQuery() ObjectQuery {
	return ObjectQuery{
		Limit: DefaultLimit,
	}
}

// isIdentifier reports whether raw is [A-Za-z_][A-Za-z0-9_]*, the shape
// of one path segment of a dotted field path.
func isIdentifier(raw string) bool {
	if len(raw) == 0 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		asciiLetter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		asciiDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !asciiLetter && c != '_' {
				return false
			}
			continue
		}
		if !asciiLetter && !asciiDigit && c != '_' {
			return false
		}
	}
	return true
}

// ValidateFieldPath validates a dotted field path ("title", "title.de",
// "created_at").
func ValidateFieldPath(raw string) error {
	if raw == "" {
		return &QueryError{Kind: QueryKindInvalidField, Value: raw}
	}
	for _, part := range strings.Split(raw, ".") {
		if !isIdentifier(part) {
			return &QueryError{Kind: QueryKindInvalidField, Value: raw}
		}
	}
	return nil
}

func parseOrderClause(raw string) (OrderClause, error) {
	trimmed := strings.TrimSpace(raw)
	direction := SortAsc
	field := trimmed
	switch {
	case strings.HasPrefix(trimmed, "-"):
		direction = SortDesc
		field = trimmed[1:]
	case strings.HasPrefix(trimmed, "+"):
		direction = SortAsc
		field = trimmed[1:]
	}
	field = strings.TrimSpace(field)
	if field == "" {
		return OrderClause{}, &QueryError{Kind: QueryKindInvalidOrder, Value: raw}
	}
	if err := ValidateFieldPath(field); err != nil {
		return OrderClause{}, err
	}
	return OrderClause{Field: field, Direction: direction}, nil
}

// ParseFilters parses a filter map such as
// {"category": "Technik", "date": {"$gte": "2026-01-01"}}.
//
// Plain scalars mean equality, arrays mean $in, and objects with
// $-prefixed keys select an operator. The input must be decoded with
// json.Decoder.UseNumber.
func ParseFilters(filterMap map[string]any) ([]ObjectFilter, error) {
	filters := make([]ObjectFilter, 0, len(filterMap))
	for _, field := range sortedStringKeys(filterMap) {
		if err := ValidateFieldPath(field); err != nil {
			return nil, err
		}
		value := filterMap[field]
		switch typed := value.(type) {
		case map[string]any:
			if len(typed) > 0 && allDollarKeys(typed) {
				for _, operator := range sortedStringKeys(typed) {
					op, err := ParseFilterOp(operator)
					if err != nil {
						return nil, err
					}
					filterValue, err := FilterValueFromJSON(typed[operator])
					if err != nil {
						return nil, err
					}
					if err := validateOperand(field, op, filterValue); err != nil {
						return nil, err
					}
					filters = append(filters, ObjectFilter{Field: field, Op: op, Value: filterValue})
				}
			} else {
				return nil, &QueryError{
					Kind:   QueryKindInvalidFilter,
					Field:  field,
					Reason: "object values must use $-prefixed operators",
				}
			}
		case []any:
			filterValue, err := FilterValueFromJSON(typed)
			if err != nil {
				return nil, err
			}
			if err := validateOperand(field, OpIn, filterValue); err != nil {
				return nil, err
			}
			filters = append(filters, ObjectFilter{Field: field, Op: OpIn, Value: filterValue})
		default:
			filterValue, err := FilterValueFromJSON(typed)
			if err != nil {
				return nil, err
			}
			if err := validateOperand(field, OpEq, filterValue); err != nil {
				return nil, err
			}
			filters = append(filters, ObjectFilter{Field: field, Op: OpEq, Value: filterValue})
		}
	}
	return filters, nil
}

func allDollarKeys(object map[string]any) bool {
	for key := range object {
		if !strings.HasPrefix(key, "$") {
			return false
		}
	}
	return true
}

func validateOperand(field string, op FilterOp, value FilterValue) error {
	var reason string
	switch {
	case op == OpIn && value.kind == valueList:
	case op == OpIn:
		reason = "$in requires an array"
	case op == OpContains && value.kind == valueStr:
	case op == OpContains:
		reason = "$contains requires a string"
	case op == OpExists && value.kind == valueBool:
	case op == OpExists:
		reason = "$exists requires a boolean"
	case !value.IsScalar():
		reason = "nested arrays are not supported"
	case (op == OpGt || op == OpGte || op == OpLt || op == OpLte) && value.kind == valueNull:
		reason = "ordering comparisons require a string or number"
	case (op == OpGt || op == OpGte || op == OpLt || op == OpLte) && value.kind == valueBool:
		reason = "ordering comparisons require a string or number"
	}
	if reason != "" {
		return &QueryError{Kind: QueryKindInvalidFilter, Field: field, Reason: reason}
	}
	return nil
}

// ObjectQueryBuilder is a fluent builder for ObjectQuery.
type ObjectQueryBuilder struct {
	query ObjectQuery
}

// NewObjectQueryBuilder starts a query with defaults.
func NewObjectQueryBuilder() ObjectQueryBuilder {
	return ObjectQueryBuilder{query: newObjectQuery()}
}

// Class restricts the query to objects of one class.
func (b ObjectQueryBuilder) Class(name string) ObjectQueryBuilder {
	b.query.ClassName = &name
	return b
}

// PathPrefix restricts the query to objects at or below a path.
func (b ObjectQueryBuilder) PathPrefix(path string) ObjectQueryBuilder {
	b.query.PathPrefix = &path
	return b
}

// Filter adds a filter condition.
func (b ObjectQueryBuilder) Filter(field string, op FilterOp, value FilterValue) ObjectQueryBuilder {
	b.query.Filters = append(b.query.Filters, ObjectFilter{Field: field, Op: op, Value: value})
	return b
}

// FilterEq adds an equality filter.
func (b ObjectQueryBuilder) FilterEq(field string, value FilterValue) ObjectQueryBuilder {
	return b.Filter(field, OpEq, value)
}

// FiltersFromJSON replaces all filters with the given JSON filter map.
func (b ObjectQueryBuilder) FiltersFromJSON(filterMap map[string]any) (ObjectQueryBuilder, error) {
	filters, err := ParseFilters(filterMap)
	if err != nil {
		return b, err
	}
	b.query.Filters = filters
	return b, nil
}

// Order appends order clauses from a spec like "date" or "-created_at".
func (b ObjectQueryBuilder) Order(spec string) (ObjectQueryBuilder, error) {
	for _, part := range strings.Split(spec, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		clause, err := parseOrderClause(part)
		if err != nil {
			return b, err
		}
		b.query.Order = append(b.query.Order, clause)
	}
	return b, nil
}

// OrderBy appends an order clause.
func (b ObjectQueryBuilder) OrderBy(field string, direction SortOrder) (ObjectQueryBuilder, error) {
	if err := ValidateFieldPath(field); err != nil {
		return b, err
	}
	b.query.Order = append(b.query.Order, OrderClause{Field: field, Direction: direction})
	return b, nil
}

// Limit sets the page size (clamped to MaxLimit).
func (b ObjectQueryBuilder) Limit(limit uint32) ObjectQueryBuilder {
	if limit < 1 {
		limit = 1
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	b.query.Limit = limit
	return b
}

// Offset sets the number of rows to skip.
func (b ObjectQueryBuilder) Offset(offset uint32) ObjectQueryBuilder {
	b.query.Offset = offset
	return b
}

// PublishedOnly restricts the query to published objects.
func (b ObjectQueryBuilder) PublishedOnly(flag bool) ObjectQueryBuilder {
	b.query.PublishedOnly = flag
	return b
}

// IncludeFolders includes folder nodes in the result.
func (b ObjectQueryBuilder) IncludeFolders(flag bool) ObjectQueryBuilder {
	b.query.IncludeFolders = flag
	return b
}

// Build finishes building.
func (b ObjectQueryBuilder) Build() ObjectQuery {
	return b.query
}

func sortedStringKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
