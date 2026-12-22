package fields

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func ruleClass(t *testing.T, field string) (ClassDefinition, error) {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(`{"fields":[` + field + `]}`))
	decoder.UseNumber()
	var raw any
	if err := decoder.Decode(&raw); err != nil {
		t.Fatal(err)
	}
	return ParseClassDefinition(raw)
}

func TestFieldRulesApplyWhenPublishing(t *testing.T) {
	for _, test := range []struct {
		field string
		value any
		code  string
	}{
		{`{"name":"f","type":"number","min":0,"max":10.5}`, json.Number("10.5"), ""},
		{`{"name":"f","type":"number","min":0}`, json.Number("-1"), "min"},
		{`{"name":"f","type":"number","max":10}`, "11", "max"},
		{`{"name":"f","type":"input","min_length":2,"max_length":3}`, "äöü", ""},
		{`{"name":"f","type":"input","min_length":2}`, "ä", "min_length"},
		{`{"name":"f","type":"input","min_length":2}`, "", ""},
		{`{"name":"f","type":"textarea","max_length":3}`, "abcd", "max_length"},
		{`{"name":"f","type":"input","pattern":"[A-Z]{2}|x"}`, "AB", ""},
		{`{"name":"f","type":"input","pattern":"[A-Z]{2}|x"}`, "xAB", "pattern"},
		{`{"name":"f","type":"input","pattern":"[A-Z]+"}`, "AB\ncd", "pattern"},
		{`{"name":"f","type":"input","localized":true,"max_length":2}`, map[string]any{"de": "ab", "en": "abc"}, "max_length"},
	} {
		definition, err := ruleClass(t, test.field)
		if err != nil {
			t.Fatalf("%s: %v", test.field, err)
		}
		data := map[string]any{"f": test.value}
		if _, err := ValidateDraftObjectData(definition, data, nil); err != nil {
			t.Errorf("%s: a draft with %v was refused: %v", test.field, test.value, err)
		}
		_, err = ValidateObjectData(definition, data, nil)
		var failures *ValidationErrors
		got := ""
		if errors.As(err, &failures) {
			got = strings.Join(failures.Fields()["f"], ",")
		}
		if got != test.code {
			t.Errorf("%s with %v = %q, want %q", test.field, test.value, got, test.code)
		}
	}
}

func TestFieldRulesAreParsedStrictly(t *testing.T) {
	for _, field := range []string{
		`{"name":"f","type":"input","min":1}`,
		`{"name":"f","type":"number","min":"1"}`,
		`{"name":"f","type":"number","min":2,"max":1}`,
		`{"name":"f","type":"number","max":1e999}`,
		`{"name":"f","type":"number","max_length":5}`,
		`{"name":"f","type":"input","max_length":1.5}`,
		`{"name":"f","type":"input","max_length":-1}`,
		`{"name":"f","type":"input","min_length":3,"max_length":2}`,
		`{"name":"f","type":"input","pattern":"["}`,
		`{"name":"f","type":"input","pattern":"a)(b"}`,
		`{"name":"f","type":"checkbox","pattern":"a"}`,
		`{"name":"f","type":"input","pattern":"` + strings.Repeat("a", 201) + `"}`,
		`{"name":"f","type":"input","completeness":"yes"}`,
	} {
		if _, err := ruleClass(t, field); err == nil {
			t.Errorf("%s was accepted", field)
		}
	}
	// The stored definition keeps the rules, zero included.
	definition, err := ruleClass(t, `{"name":"f","type":"number","min":0,"completeness":true}`)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(definition.Fields[0])
	if err != nil || !strings.Contains(string(encoded), `"min":0`) || !strings.Contains(string(encoded), `"completeness":true`) {
		t.Fatalf("definition = %s, %v", encoded, err)
	}
}

func TestCompleteness(t *testing.T) {
	definition, err := ruleClass(t, `{"name":"title","type":"input","localized":true,"required":true},
		{"name":"text","type":"textarea","localized":true,"completeness":true,"min_length":5},
		{"name":"price","type":"number","completeness":true},
		{"name":"note","type":"input"}`)
	if err != nil {
		t.Fatal(err)
	}
	got := Completeness(definition, map[string]any{
		"title": map[string]any{"de": "Zelt", "en": " "},
		"text":  map[string]any{"de": "Kurz", "en": "Long enough"},
		"price": json.Number("0"),
	}, []string{"de", "en", "fr"})
	want := []LanguageCompleteness{
		{Language: "de", Filled: 2, Total: 3, Percent: 66, Missing: []string{}, Invalid: []string{"text"}},
		{Language: "en", Filled: 2, Total: 3, Percent: 66, Missing: []string{"title"}, Invalid: []string{}},
		{Language: "fr", Filled: 1, Total: 3, Percent: 33, Missing: []string{"title", "text"}, Invalid: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("completeness = %+v, want %+v", got, want)
	}
	plain, _ := ruleClass(t, `{"name":"price","type":"number","required":true}`)
	if got := Completeness(plain, nil, []string{"de", "en"}); len(got) != 1 || got[0].Language != "" || got[0].Percent != 0 {
		t.Fatalf("plain class = %+v", got)
	}
	none, _ := ruleClass(t, `{"name":"note","type":"input"}`)
	if got := Completeness(none, nil, []string{"de"}); got != nil {
		t.Fatalf("class without counted fields = %+v", got)
	}
}
