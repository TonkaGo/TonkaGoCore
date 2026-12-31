package main

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const (
	shop    = "github.com/TonkaGo/TonkaGoShop"
	foreign = "github.com/company/my-shop"
)

func TestParseRequest(t *testing.T) {
	for argument, want := range map[string]request{
		"shop":                     {shop, "upgrade"},
		"Shop":                     {shop, "upgrade"},
		"tonkago/shop":             {shop, "upgrade"},
		"shop@2026.12.0":           {shop, "v1.202612.0"},
		"shop@v1.202612.0":         {shop, "v1.202612.0"},
		foreign:                    {foreign, "upgrade"},
		foreign + "/bundle@v1.2.3": {foreign + "/bundle", "v1.2.3"},
	} {
		got, err := parseRequest(argument)
		if err != nil || got != want {
			t.Errorf("%s = %+v, %v; want %+v", argument, got, err, want)
		}
	}
	for _, argument := range []string{"", "unknown", "core", "studio@2026.12.0", "shop@", "shop@-x", "-x", "../shop", "github.com/a/../b", "https://github.com/a/b", "github.com/a b"} {
		if got, err := parseRequest(argument); err == nil {
			t.Errorf("%q was accepted as %+v", argument, got)
		}
	}
}

func TestGeneratedFile(t *testing.T) {
	bundles := []string{shop, foreign, "example.com/other/shop", "example.com/x/func", "example.com/x/tonkago", "example.com/x/2go"}
	source, err := render(bundles)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := registered(source); err != nil || !slices.Equal(got, bundles) {
		t.Fatalf("registered = %v, %v\n%s", got, err, source)
	}
	empty, err := render(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "", empty, 0); err != nil {
		t.Fatal(err)
	}
	if got, err := registered(empty); err != nil || len(got) != 0 {
		t.Fatalf("empty = %v, %v", got, err)
	}
}

const (
	goMod = `module example.com/site

go 1.27.5

require github.com/TonkaGo/TonkaGoCore v1.202612.0

require (
	github.com/TonkaGo/TonkaGoStudio/translations v1.202612.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
)
`
	dockerfile = `FROM golang:1.27.5-bookworm AS builder
FROM ghcr.io/tonkago/core:2026.12.0
COPY --from=ghcr.io/tonkago/studio:2026.12.0 /dist ./admin-dist
`
	mainFile = "package main\n\nimport tonkago \"github.com/TonkaGo/TonkaGoCore\"\n\nfunc main() { _ = tonkago.Run(nil, nil, bundles()...) }\n"
)

// site creates a project and a docker program that acts as the script says.
func site(t *testing.T, docker string) project {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script in PATH")
	}
	p := project{root: t.TempDir()}
	empty, err := render(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"go.mod": goMod, "go.sum": "sum\n", "Dockerfile": dockerfile,
		mainDir + "/main.go": mainFile, bundlesFile: string(empty),
	} {
		write(t, p, name, content)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\n"+docker), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// No repository of the computer takes part.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(p.root))
	return p
}

func write(t *testing.T, p project, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p.path(name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.path(name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p project, name string) string {
	t.Helper()
	content, err := os.ReadFile(p.path(name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// newer acts like go get of a bundle that needs a newer core.
const newer = `case "$*" in
*"go get"*) sed -i 's/v1.202612.0/v1.202701.2/; s/^go 1.27.5/go 1.27.6/; s#^require github.com/TonkaGo/TonkaGoCore.*#&\nrequire github.com/TonkaGo/TonkaGoShop v1.202701.0#' go.mod; echo "$*" >args ;;
*--iidfile*) echo image >"$3" ;;
`

func TestRequireAndRemove(t *testing.T) {
	p := site(t, newer+"esac\n")
	if err := p.require(context.Background(), []string{"shop"}, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.bundles(); !slices.Equal(got, []string{shop}) {
		t.Errorf("bundles = %v", got)
	}
	want := strings.NewReplacer("1.27.5", "1.27.6", "2026.12.0", "2027.1.2").Replace(dockerfile)
	if got := read(t, p, "Dockerfile"); got != want {
		t.Errorf("Dockerfile = %s", got)
	}
	if got := read(t, p, "args"); !strings.HasSuffix(got, " sh "+shop+"@upgrade\n") {
		t.Errorf("docker got %s", got)
	}
	if err := p.require(context.Background(), []string{"shop"}, false); err == nil || !strings.Contains(err.Error(), "installed already") {
		t.Errorf("second require = %v", err)
	}
	if err := p.remove(context.Background(), []string{"shop"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.bundles(); len(got) != 0 {
		t.Errorf("bundles = %v", got)
	}
	if err := p.remove(context.Background(), []string{"shop"}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("second remove = %v", err)
	}
}

func TestFailuresRestoreTheProject(t *testing.T) {
	for name, docker := range map[string]string{
		"modules": "echo no such module >&2; echo broken >go.mod; exit 1\n",
		"build":   newer + "esac\ncase \"$1\" in build) exit 1 ;; esac\n",
		"check":   newer + "*version*) exit 1 ;;\nesac\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := site(t, docker)
			before := read(t, p, bundlesFile)
			if err := p.require(context.Background(), []string{"shop"}, false); err == nil || !strings.Contains(err.Error(), "Nothing was changed") {
				t.Fatalf("error = %v", err)
			}
			if read(t, p, "go.mod") != goMod || read(t, p, "Dockerfile") != dockerfile || read(t, p, bundlesFile) != before {
				t.Error("the files did not go back")
			}
		})
	}
}

func TestRequireRefuses(t *testing.T) {
	// Docker must not run at all.
	p := site(t, "echo started >started\nexit 1\n")
	refused := func(want string, names ...string) {
		t.Helper()
		if err := p.require(context.Background(), names, false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v = %v, want %q", names, err, want)
		}
	}
	stdin := os.Stdin
	defer func() { os.Stdin = stdin }()
	os.Stdin, _ = os.Open(os.DevNull)
	refused("nothing was changed", foreign)
	refused("installed already", "shop", "shop")
	write(t, p, "controllers/shop.go", "package controllers\n\nimport _ \""+shop+"\"\n")
	refused("controllers/shop.go registers", "shop")
	write(t, p, mainDir+"/main.go", strings.Replace(mainFile, ", bundles()...", "", 1))
	refused("Prepare it once", "seo")
	if _, err := os.Stat(p.path("started")); err == nil {
		t.Error("docker was started")
	}
}
