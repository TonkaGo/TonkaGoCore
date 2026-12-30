package render

import (
	"bytes"
	"context"
	"html/template"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editablesLoader "github.com/TonkaGo/TonkaGoCore/internal/editables"
	"github.com/TonkaGo/TonkaGoCore/internal/formview"
	"github.com/TonkaGo/TonkaGoCore/site"
)

const (
	referenceFile = "../../docs/function-reference.md"
	editablesFile = "../../docs/editables.md"
)

func readGuide(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// guideSection returns the text below a heading up to the next one of the same level.
func guideSection(t *testing.T, guide, heading string) string {
	t.Helper()
	_, rest, found := strings.Cut(guide, "\n"+heading+"\n")
	if !found {
		t.Fatalf("missing section %q", heading)
	}
	level, _, _ := strings.Cut(heading, " ")
	section, _, _ := strings.Cut(rest, "\n"+level+" ")
	return section
}

// publicNames lists the methods of a type and, with fields, its exported
// fields. Left out are the Set… methods the host wires a view with, the
// methods of context.Context and the named names.
func publicNames(value any, fields bool, except ...string) []string {
	skip := map[string]bool{}
	for _, name := range except {
		skip[name] = true
	}
	contextType := reflect.TypeFor[context.Context]()
	for i := range contextType.NumMethod() {
		skip[contextType.Method(i).Name] = true
	}
	typ := reflect.TypeOf(value)
	var names []string
	for i := range typ.NumMethod() {
		if name := typ.Method(i).Name; !skip[name] {
			names = append(names, name)
		}
	}
	if fields {
		for _, field := range reflect.VisibleFields(typ.Elem()) {
			if field.IsExported() && !field.Anonymous && !skip[field.Name] {
				names = append(names, field.Name)
			}
		}
	}
	return names
}

// hostMethods are the methods of the document view that only the core calls.
func hostMethods(typ reflect.Type) []string {
	var names []string
	for i := range typ.NumMethod() {
		if name := typ.Method(i).Name; strings.HasPrefix(name, "Set") {
			names = append(names, name)
		}
	}
	return names
}

func mentions(text, call string) bool {
	return regexp.MustCompile(regexp.QuoteMeta(call) + `\b`).MatchString(text)
}

// TestFunctionReferenceIsComplete fails when a function for templates or
// controllers has no entry in docs/function-reference.md.
func TestFunctionReferenceIsComplete(t *testing.T) {
	guide := readGuide(t, referenceFile)
	view := &DocumentView{}
	host := hostMethods(reflect.TypeOf(view))
	namespaces := []string{"Editable", "Asset", "Object", "Document", "Translation"}
	for _, group := range []struct {
		section, prefix string
		names           []string
	}{
		{"## Document", ".Doc.", publicNames(view, false, append(append(host, namespaces...), "TreeOptions")...)},
		{"## Editables", ".Doc.Editable.", publicNames(DocumentEditables{}, false)},
		{"## Editables", ".Doc.Editable.", publicNames(BrickEditables{}, false)},
		{"## Assets", ".Doc.Asset.", publicNames(DocumentAssets{}, false)},
		{"## Assets", ".Doc.Asset.", publicNames(BrickAssets{}, false)},
		{"## Assets", "$thumb.", publicNames(Thumbnail{}, false)},
		{"## Assets", "$video.", publicNames(VideoThumbnail{}, false)},
		{"## Objects", ".Doc.Object.", publicNames(DocumentObjects{}, false)},
		{"## Other documents", ".Doc.Document.", publicNames(DocumentDocuments{}, false)},
		{"## Translations", ".Doc.Translation.", publicNames(DocumentTranslations{}, false)},
		{"## Trees", ".Doc.", []string{"TreeOptions", "Tree.Documents", "Tree.Assets", "Tree.Objects"}},
		{"## Trees", ".Doc.Tree.Documents.", publicNames(site.Tree{}, false, "ByPath")},
		{"## Trees", ".Doc.Tree.Assets.", []string{"ByPath"}},
		{"## Bricks", ".Doc.", publicNames(&BrickDocumentView{}, false)},
		// Attach, Configure and ForBrick are called by the core.
		{"## Form", ".Form.", publicNames(&formview.View{}, false, "Attach", "Configure", "ForBrick")},
		{"## Form", ".Form.", publicNames(&formview.Bound{}, false)},
		{"## Form", ".Form.", publicNames(BrickForm{}, false)},
		{"## Page action", "c.", publicNames(&site.Context{}, true)},
		{"## Form action", "c.", publicNames(&site.FormContext{}, true)},
		{"## Brick action", "c.", publicNames(&site.BrickContext{}, true)},
	} {
		text := guideSection(t, guide, group.section)
		if len(group.names) == 0 {
			t.Errorf("%s: no names for %q", group.section, group.prefix)
		}
		for _, name := range group.names {
			if !mentions(text, group.prefix+name) {
				t.Errorf("docs/function-reference.md, %s: %s%s is not described", group.section, group.prefix, name)
			}
		}
	}

	// A brick form has the form action plus its own names.
	inherited := publicNames(&site.FormContext{}, true, "Brick")
	own := guideSection(t, guide, "## Brick form")
	for _, name := range publicNames(&site.BrickFormContext{}, true, inherited...) {
		if !mentions(own, "c."+name) {
			t.Errorf("docs/function-reference.md, ## Brick form: c.%s is not described", name)
		}
	}

	functions := guideSection(t, guide, "## Global functions")
	for name := range TemplateFuncs() {
		if !regexp.MustCompile(`\n\| .[^|]*[{=( ]` + name + ` `).MatchString(functions) {
			t.Errorf("docs/function-reference.md, ## Global functions: %s is not described", name)
		}
	}
}

// TestEditableGuideIsComplete fails when an editable has no section with
// an example, its options and its stored value.
func TestEditableGuideIsComplete(t *testing.T) {
	guide := readGuide(t, editablesFile)
	for _, name := range publicNames(DocumentEditables{}, false) {
		if !mentions(guide, ".Doc.Editable."+name) {
			t.Errorf("docs/editables.md: .Doc.Editable.%s is not described", name)
		}
	}
	rows := regexp.MustCompile(`(?m)^\| \[(.+?)\]\(#`).FindAllStringSubmatch(guideSection(t, guide, "## Overview"), -1)
	listed := map[string]bool{}
	for _, row := range rows {
		title := row[1]
		listed[strings.ToLower(title)] = true
		if title == "Own types" {
			continue
		}
		heading := "### " + title
		if !strings.Contains(guide, "\n"+heading+"\n") {
			heading = "## " + title
		}
		section := guideSection(t, guide, heading)
		// "## Image" ends at the next "## ", "### X" also at the next group.
		section, _, _ = strings.Cut(section, "\n## ")
		if !strings.Contains(section, "```") {
			t.Errorf("docs/editables.md, %s: example missing", heading)
		}
		if title == "Brick" {
			continue // takes the fields of the brick and stores nothing
		}
		if !strings.Contains(section, "| Option |") && !strings.Contains(section, "No options.") {
			t.Errorf("docs/editables.md, %s: options missing", heading)
		}
		if !strings.Contains(section, "Stored ") {
			t.Errorf("docs/editables.md, %s: stored value missing", heading)
		}
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	for _, definition := range types.Types() {
		if !listed[strings.TrimPrefix(definition.Key, "core/")] {
			t.Errorf("docs/editables.md: type %s is not in the overview", definition.Key)
		}
	}
}

// TestDocumentedFunctionsExist fails when a guide names a function that
// was renamed or removed.
func TestDocumentedFunctionsExist(t *testing.T) {
	view := reflect.TypeOf(&DocumentView{})
	namespaces := map[string]reflect.Type{
		"Editable": reflect.TypeFor[DocumentEditables](), "Asset": reflect.TypeFor[DocumentAssets](),
		"Object": reflect.TypeFor[DocumentObjects](), "Document": reflect.TypeFor[DocumentDocuments](),
		"Translation": reflect.TypeFor[DocumentTranslations](),
	}
	call := regexp.MustCompile(`\.Doc\.([A-Z]\w*)(?:\.([A-Z]\w*))?`)
	for _, file := range []string{referenceFile, editablesFile, "../../docs/template-helpers.md"} {
		for _, match := range call.FindAllStringSubmatch(readGuide(t, file), -1) {
			if match[1] == "Tree" {
				continue // a field, covered by its own section
			}
			_, exists := view.MethodByName(match[1])
			if namespace, ok := namespaces[match[1]]; ok && match[2] != "" {
				_, exists = namespace.MethodByName(match[2])
			}
			if !exists {
				t.Errorf("%s names %s, which does not exist", file, match[0])
			}
		}
	}
}

// TestFunctionReferenceExamples runs the examples of the reference and
// compares the stated results of the global functions.
func TestFunctionReferenceExamples(t *testing.T) {
	guide := readGuide(t, referenceFile)
	row := regexp.MustCompile("(?m)^\\| `(\\{\\{.*?\\}\\})` \\| (?:`([^`]*)`)?")
	run := func(t *testing.T, source string, editmode bool) string {
		t.Helper()
		tmpl, err := template.New("example").Funcs(TemplateFuncs()).Parse(source)
		if err != nil {
			t.Errorf("%s: %v", source, err)
			return ""
		}
		view := testView(t, nil, editmode)
		view.SetPropertyResolver(func(context.Context, string) (*PropertyValue, error) { return &PropertyValue{}, nil })
		view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
			return &core.Asset{ID: id, Type: core.AssetTypeImage}, nil
		})
		view.SetAssetByPath(func(context.Context, string) (*core.Asset, error) {
			return &core.Asset{ID: 42, Type: core.AssetTypeImage}, nil
		})
		view.SetAssetFolderAssets(func(context.Context, int64, bool, string) ([]core.Asset, error) { return nil, nil })
		view.SetRouteBuilder(func(string, map[string]string) (string, error) { return "/news/5", nil })
		view.SetLanguageSupport(LanguageSupport{Language: "en", DefaultLanguage: "en"})
		view.SetTranslationRecorder(func(context.Context, string, string, string) error { return nil })
		var out bytes.Buffer
		if err := tmpl.Execute(&out, map[string]any{"Doc": view}); err != nil {
			t.Errorf("%s: %v", source, err)
		}
		return out.String()
	}
	for _, heading := range []string{
		"## Document", "## Editables", "## Assets", "## Objects", "## Other documents", "## Translations", "## Trees",
	} {
		rows := row.FindAllStringSubmatch(guideSection(t, guide, heading), -1)
		if len(rows) == 0 {
			t.Errorf("%s: no examples", heading)
		}
		for _, match := range rows {
			run(t, match[1], false)
			run(t, match[1], true)
		}
	}
	for _, match := range row.FindAllStringSubmatch(guideSection(t, guide, "## Global functions"), -1) {
		if got := run(t, match[1], false); match[2] != "" && got != match[2] {
			t.Errorf("%s = %q, the reference says %q", match[1], got, match[2])
		}
	}
	for _, match := range row.FindAllStringSubmatch(guideSection(t, guide, "## Form"), -1) {
		if _, err := template.New("form").Funcs(TemplateFuncs()).Parse(match[1]); err != nil {
			t.Errorf("%s: %v", match[1], err)
		}
	}
	for _, block := range regexp.MustCompile("(?s)```(?:html|gotemplate)\\n(.*?)```").FindAllStringSubmatch(readGuide(t, editablesFile), -1) {
		if strings.Contains(block[1], `"image" (dict "asset_id"`) {
			continue // needs an installed image brick
		}
		run(t, block[1], false)
		run(t, block[1], true)
	}
}
