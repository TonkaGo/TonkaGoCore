package core

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func jsonValue(t *testing.T, raw string) any {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	return value
}

func queryErr(t *testing.T, err error) QueryError {
	t.Helper()
	var qe *QueryError
	if !errors.As(err, &qe) {
		t.Fatalf("want QueryError, got %v", err)
	}
	return *qe
}

func filterMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	value := jsonValue(t, raw)
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("want JSON object, got %T", value)
	}
	return object
}

func TestBuildsAQueryWithDefaults(t *testing.T) {
	query := NewObjectQueryBuilder().Class("NewsArticle").Build()
	if query.ClassName == nil || *query.ClassName != "NewsArticle" {
		t.Fatalf("class_name = %v", query.ClassName)
	}
	if query.Limit != DefaultLimit {
		t.Fatalf("limit = %d, want %d", query.Limit, DefaultLimit)
	}
	if query.Offset != 0 {
		t.Fatalf("offset = %d, want 0", query.Offset)
	}
	if query.PublishedOnly {
		t.Fatal("published_only must default to false")
	}
	if query.IncludeFolders {
		t.Fatal("include_folders must default to false")
	}
	if len(query.Filters) != 0 {
		t.Fatalf("filters = %v", query.Filters)
	}
}

func TestClampsTheLimit(t *testing.T) {
	query := NewObjectQueryBuilder().Limit(10000).Build()
	if query.Limit != MaxLimit {
		t.Fatalf("limit = %d, want %d", query.Limit, MaxLimit)
	}
	query = NewObjectQueryBuilder().Limit(0).Build()
	if query.Limit != 1 {
		t.Fatalf("limit = %d, want 1", query.Limit)
	}
}

func TestParsesFilterMaps(t *testing.T) {
	filterMap := filterMap(t, `{
		"category": "Technik",
		"date": { "$gte": "2026-01-01" },
		"views": { "$lt": 100 },
		"tags": ["a", "b"],
		"featured": true,
		"teaser": { "$contains": "Hallo" },
		"image": { "$exists": true }
	}`)
	filters, err := ParseFilters(filterMap)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if len(filters) != 7 {
		t.Fatalf("filters = %d, want 7", len(filters))
	}
	opOf := func(field string) FilterOp {
		t.Helper()
		for _, filter := range filters {
			if filter.Field == field {
				return filter.Op
			}
		}
		t.Fatalf("missing filter %s", field)
		return 0
	}
	if opOf("category") != OpEq {
		t.Fatalf("category op = %v", opOf("category"))
	}
	if opOf("date") != OpGte {
		t.Fatalf("date op = %v", opOf("date"))
	}
	if opOf("views") != OpLt {
		t.Fatalf("views op = %v", opOf("views"))
	}
	if opOf("tags") != OpIn {
		t.Fatalf("tags op = %v", opOf("tags"))
	}
	if opOf("featured") != OpEq {
		t.Fatalf("featured op = %v", opOf("featured"))
	}
	if opOf("teaser") != OpContains {
		t.Fatalf("teaser op = %v", opOf("teaser"))
	}
	if opOf("image") != OpExists {
		t.Fatalf("image op = %v", opOf("image"))
	}
	for _, filter := range filters {
		if filter.Field == "featured" {
			if !filter.Value.Equal(FilterBool(true)) {
				t.Fatalf("featured value = %v", filter.Value)
			}
			return
		}
	}
	t.Fatal("missing filter featured")
}

func TestRejectsUnknownOperatorsAndBadFields(t *testing.T) {
	_, err := ParseFilters(filterMap(t, `{ "date": { "$between": [1, 2] } }`))
	want := QueryError{Kind: QueryKindUnknownOperator, Value: "$between"}
	if got := queryErr(t, err); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	_, err = ParseFilters(filterMap(t, `{ "my title": "x" }`))
	got := queryErr(t, err)
	if got.Kind != QueryKindInvalidField {
		t.Fatalf("kind = %q, want %q", got.Kind, QueryKindInvalidField)
	}
	if got.Value != "my title" {
		t.Fatalf("value = %q", got.Value)
	}

	_, err = ParseFilters(filterMap(t, `{ "title": { "de": "x" } }`))
	got = queryErr(t, err)
	if got.Kind != QueryKindInvalidFilter {
		t.Fatalf("kind = %q, want %q", got.Kind, QueryKindInvalidFilter)
	}
}

func TestValidatesOperatorOperands(t *testing.T) {
	cases := []string{
		`{ "tags": { "$in": "a" } }`,
		`{ "title": { "$contains": 5 } }`,
		`{ "title": { "$exists": "yes" } }`,
		`{ "title": { "$gt": true } }`,
	}
	for _, raw := range cases {
		_, err := ParseFilters(filterMap(t, raw))
		if err == nil {
			t.Fatalf("%s must be rejected", raw)
		}
		if got := queryErr(t, err); got.Kind != QueryKindInvalidFilter {
			t.Fatalf("%s: kind = %q, want %q", raw, got.Kind, QueryKindInvalidFilter)
		}
	}
}

func TestParsesOrderSpecs(t *testing.T) {
	builder, err := NewObjectQueryBuilder().Order("-date, title")
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	query := builder.Build()
	want := []OrderClause{
		{Field: "date", Direction: SortDesc},
		{Field: "title", Direction: SortAsc},
	}
	if !reflect.DeepEqual(query.Order, want) {
		t.Fatalf("order = %+v, want %+v", query.Order, want)
	}

	_, err = NewObjectQueryBuilder().Order("-my title")
	if got := queryErr(t, err); got.Kind != QueryKindInvalidField {
		t.Fatalf("kind = %q, want %q", got.Kind, QueryKindInvalidField)
	}
	_, err = NewObjectQueryBuilder().Order("-")
	if got := queryErr(t, err); got.Kind != QueryKindInvalidOrder {
		t.Fatalf("kind = %q, want %q", got.Kind, QueryKindInvalidOrder)
	}
}

func TestDottedPathsAreAccepted(t *testing.T) {
	filters, err := ParseFilters(filterMap(t, `{ "title.de": "Hallo" }`))
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if filters[0].Field != "title.de" {
		t.Fatalf("field = %q", filters[0].Field)
	}
	if err := ValidateFieldPath("created_at"); err != nil {
		t.Fatalf("created_at is valid: %v", err)
	}
	if err := ValidateFieldPath("1abc"); err == nil {
		t.Fatal("1abc is invalid")
	}
	if err := ValidateFieldPath("a..b"); err == nil {
		t.Fatal("a..b is invalid")
	}
}

func TestFilterValueFromJSONScalars(t *testing.T) {
	decoder := json.NewDecoder(strings.NewReader(`["text", 1.5, true, null, [1, "a"]]`))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		t.Fatalf("invalid test JSON: %v", err)
	}
	value, err := FilterValueFromJSON(raw)
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	want := FilterList([]FilterValue{
		FilterStr("text"),
		FilterNumber(1.5),
		FilterBool(true),
		FilterNull,
		FilterList([]FilterValue{FilterNumber(1), FilterStr("a")}),
	})
	if !value.Equal(want) {
		t.Fatalf("value = %v, want %v", value, want)
	}
}
