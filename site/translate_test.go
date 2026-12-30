package site

import (
	"context"
	"errors"
	"testing"
)

func TestContextT(t *testing.T) {
	var got []any
	translate := func(key string, args ...any) (string, error) {
		got = args
		if key == "broken" {
			return "", errors.New("unavailable")
		}
		return "Filme", nil
	}
	page := NewContext(context.Background(), DocumentRequest{Translate: translate})
	brick := &BrickContext{Context: context.Background(), Translate: translate}
	for name, call := range map[string]func(string, ...any) string{"page": page.T, "brick": brick.T} {
		if text := call("films.label", "shop", Vars{"n": 1}); text != "Filme" || len(got) != 2 || got[0] != "shop" {
			t.Fatalf("%s: T = %q, args = %v", name, text, got)
		}
		if text := call("broken"); text != "broken" {
			t.Fatalf("%s: failed T = %q", name, text)
		}
	}
	if text := (&BrickContext{}).T("key"); text != "key" {
		t.Fatalf("unwired T = %q", text)
	}
}

func TestFormContextT(t *testing.T) {
	c := NewFormContext(context.Background(), DocumentFormRequest{
		Translate: func(key string) string { return map[string]string{"thanks": "Danke {name}"}[key] },
		TranslateIn: func(domain, key string) string {
			return map[string]string{"shop/thanks": "Merci {name}"}[domain+"/"+key]
		},
	})
	for _, test := range []struct {
		want, key string
		args      []any
	}{
		{"Danke {name}", "thanks", nil},
		{"Danke Sam", "thanks", []any{Vars{"name": "Sam"}}},
		{"Merci Sam", "thanks", []any{"shop", Vars{"name": "Sam"}}},
		{"Hi Sam", "Hi {name}", []any{Vars{"name": "Sam"}}},
		{"missing", "missing", []any{"shop"}},
		{"thanks", "thanks", []any{"shop", "extra"}},
	} {
		if got := c.T(test.key, test.args...); got != test.want {
			t.Errorf("T(%q, %v) = %q, want %q", test.key, test.args, got, test.want)
		}
	}
	if got := NewFormContext(context.Background(), DocumentFormRequest{}).T("key", "shop"); got != "key" {
		t.Errorf("unwired T = %q", got)
	}
}
