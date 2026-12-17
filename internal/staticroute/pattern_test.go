package staticroute

import "testing"

func TestMatchAndBuild(t *testing.T) {
	p, err := Compile("/archiv/{year:[0-9]{4}}/{slug}")
	if err != nil {
		t.Fatal(err)
	}
	values, ok := p.Match("/archiv/2026/hallo-welt")
	if !ok || values["year"] != "2026" || values["slug"] != "hallo-welt" {
		t.Fatalf("match: %v %v", values, ok)
	}
	if _, ok := p.Match("/archiv/26/x"); ok {
		t.Error("year regex ignored")
	}
	if _, ok := p.Match("/archiv/2026/a/b"); ok {
		t.Error("placeholder spans segments")
	}
	if _, ok := p.Match("/archiv/2026/x/"); !ok {
		t.Error("trailing slash rejected")
	}
	built, err := p.Build(map[string]string{"year": "2026", "slug": "a b"})
	if err != nil || built != "/archiv/2026/a%20b" {
		t.Errorf("build: %q %v", built, err)
	}
	if _, err := p.Build(map[string]string{"year": "26", "slug": "x"}); err == nil {
		t.Error("bad year built")
	}
	if _, err := p.Build(map[string]string{"year": "2026"}); err == nil {
		t.Error("missing slug built")
	}
	if got := p.Names(); len(got) != 2 || got[0] != "year" {
		t.Errorf("names %v", got)
	}
}

func TestCompileRejects(t *testing.T) {
	for _, bad := range []string{"news/{id}", "/a/{id}/{id}", "/a/{}", "/a/{x", "/a/{x:(}", "/a b", "/a?x"} {
		if _, err := Compile(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	p, err := Compile("/news")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Match("/news"); !ok {
		t.Error("plain path does not match")
	}
}

func TestPimcoreStyleVariablesAndReverse(t *testing.T) {
	p, err := New(`/shop/([a-z-]+)/(\d+)`, "category, id", "/shop/%category/%id")
	if err != nil {
		t.Fatal(err)
	}
	values, ok := p.Match("/shop/shoes/42")
	if !ok || values["category"] != "shoes" || values["id"] != "42" {
		t.Fatalf("match: %v %v", values, ok)
	}
	if _, ok := p.Match("/shop/Shoes/42"); ok {
		t.Error("group regex ignored")
	}
	built, err := p.Build(map[string]string{"category": "boots", "id": "7"})
	if err != nil || built != "/shop/boots/7" {
		t.Errorf("build: %q %v", built, err)
	}
	braces, err := New(`/a/(.+)`, "slug", "/a/{slug}")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := braces.Build(map[string]string{"slug": "x y"}); got != "/a/x%20y" {
		t.Errorf("braces reverse: %q", got)
	}
	for name, args := range map[string][3]string{
		"group count":     {`/a/(\d+)/(\d+)`, "id", "/a/%id"},
		"unknown reverse": {`/a/(\d+)`, "id", "/a/%nope"},
		"duplicate":       {`/a/(\d+)/(\d+)`, "id,id", "/a"},
		"bad name":        {`/a/(\d+)`, "1id", "/a"},
		"bad regex":       {`/a/(`, "id", "/a"},
	} {
		if _, err := New(args[0], args[1], args[2]); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	noReverse, err := New(`/a/(\d+)`, "id", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := noReverse.Build(map[string]string{"id": "1"}); err == nil {
		t.Error("build without reverse succeeded")
	}
	if _, ok := noReverse.Match("/a/5"); !ok {
		t.Error("match without reverse fails")
	}
}
