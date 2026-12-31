package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	editablesLoader "github.com/TonkaGo/TonkaGoCore/internal/editables"
)

func editableRows(rows ...core.DocumentEditable) []core.DocumentEditable {
	return rows
}

func row(name, typ string, data any) core.DocumentEditable {
	encoded, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return core.DocumentEditable{Name: name, Type: typ, Data: encoded}
}

func testView(t *testing.T, editables []core.DocumentEditable, editmode bool) *DocumentView {
	t.Helper()
	// Bricks are folder extensions (TonkaGoBricks): the tests write a
	// minimal headline brick into the brick dir instead of seeding.
	dir := t.TempDir()
	folder := filepath.Join(dir, "headline")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"),
		[]byte(`{"key":"headline","label":"Headline","fields":[{"name":"text","type":"input"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"),
		[]byte(`<h2>{{ .text }}</h2>`), 0o644); err != nil {
		t.Fatal(err)
	}
	bricksReg, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	return NewDocumentView(context.Background(), editables, bricksReg, types, func(assetID, thumbnail string) string {
		if thumbnail == "" {
			return "/assets/" + assetID
		}
		return "/thumb/" + thumbnail + "/" + assetID
	}, editmode, nil)
}

func TestInputRendersStoredValue(t *testing.T) {
	view := testView(t, editableRows(row("headline", "input", map[string]any{"text": "Willkommen"})), false)
	got := string(view.input("headline"))
	if !contains(got, "Willkommen") {
		t.Fatalf("input = %q", got)
	}
	if missing := string(view.input("other")); missing != "" {
		t.Fatalf("unset input = %q", missing)
	}
}

func TestInputEditmodeMarker(t *testing.T) {
	view := testView(t, editableRows(row("headline", "input", map[string]any{"text": "Titel"})), true)
	got := string(view.input("headline", Options{"placeholder": "Überschrift eingeben..."}))
	for _, want := range []string{
		`data-tonkago-editable="headline"`,
		`data-tonkago-type="input"`,
		`data-tonkago-value="Titel"`,
		`data-tonkago-placeholder="Überschrift eingeben..."`,
	} {
		if !contains(got, want) {
			t.Fatalf("marker missing %q in %q", want, got)
		}
	}
}

func TestWysiwygToolbarOption(t *testing.T) {
	edit := testView(t, nil, true)
	standard, err := edit.wysiwyg("body")
	if err != nil || strings.Contains(string(standard), "data-tonkago-toolbar") {
		t.Fatalf("default toolbar = %s, %v", standard, err)
	}
	markup, err := edit.wysiwyg("body", Options{"toolbar": []string{"bold", "internalLink"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(markup), `data-tonkago-toolbar="[&#34;bold&#34;,&#34;internalLink&#34;]"`) {
		t.Fatalf("toolbar marker missing: %s", markup)
	}
	tmpl, err := template.New("page").Funcs(TemplateFuncs()).Parse(`{{ .Editable.Wysiwyg "body" (dict "toolbar" (slice "bold" "internalLink")) }}`)
	if err != nil {
		t.Fatal(err)
	}
	var rendered strings.Builder
	if err := tmpl.Execute(&rendered, edit); err != nil || !strings.Contains(rendered.String(), `data-tonkago-toolbar="[&#34;bold&#34;,&#34;internalLink&#34;]"`) {
		t.Fatalf("template toolbar = %s, %v", rendered.String(), err)
	}
	empty, err := edit.wysiwyg("body", Options{"toolbar": []string{}})
	if err != nil || !strings.Contains(string(empty), `data-tonkago-toolbar="[]"`) {
		t.Fatalf("empty toolbar = %s, %v", empty, err)
	}
	escaped, err := edit.wysiwyg("body", Options{"toolbar": []string{`"><script>alert(1)</script>`}})
	if err != nil || strings.Contains(string(escaped), "<script>") || strings.Contains(string(escaped), `"><script`) {
		t.Fatalf("unsafe toolbar attribute = %s, %v", escaped, err)
	}
	if _, err := edit.wysiwyg("body", Options{"toolbar": make(chan int)}); err == nil {
		t.Fatal("unserializable toolbar accepted")
	}
	public := testView(t, editableRows(row("body", "wysiwyg", map[string]any{"text": "<p>Text</p>"})), false)
	result, err := public.wysiwyg("body", Options{"toolbar": []string{"bold"}})
	if err != nil || strings.Contains(string(result), "data-tonkago-toolbar") {
		t.Fatalf("public output = %s, %v", result, err)
	}
}

func TestBrickTextEditablesUsePageRenderers(t *testing.T) {
	for _, editmode := range []bool{false, true} {
		view := testView(t, editableRows(
			row("title", "input", map[string]any{"text": `Titel & Text`}),
			row("note", "textarea", map[string]any{"text": `Titel & Text`}),
			row("body", "wysiwyg", map[string]any{"text": `<p>Text</p>`}),
		), editmode)
		brick := &BrickDocumentView{view: view, data: map[string]any{
			"title": `Titel & Text`, "note": `Titel & Text`, "body": `<p>Text</p>`,
		}}
		input, err := brick.input("title", Options{"placeholder": "Titel"})
		if err != nil || input != view.input("title", Options{"placeholder": "Titel"}) {
			t.Fatalf("brick input = %q, %v", input, err)
		}
		textarea, err := brick.textarea("note")
		if err != nil || textarea != view.textarea("note") {
			t.Fatalf("brick textarea = %q, %v", textarea, err)
		}
		options := Options{"toolbar": []string{"bold"}}
		want, err := view.wysiwyg("body", options)
		if err != nil {
			t.Fatal(err)
		}
		got, err := brick.wysiwyg("body", options)
		if err != nil || got != want {
			t.Fatalf("brick wysiwyg = %q, %v; want %q", got, err, want)
		}
		missing, err := brick.input("missing")
		if err != nil || missing != view.input("missing") {
			t.Fatalf("missing brick input = %q, %v", missing, err)
		}
	}
}

func TestStoredEditableTypeMustMatchPlacedKind(t *testing.T) {
	view := testView(t, editableRows(
		row("teaser", "input", map[string]any{"object_id": "7", "text": "x"}),
		row("rel", "input", map[string]any{"value": map[string]any{"type": "object", "id": "7"}}),
	), false)
	resolved := false
	view.snippetResolver = func(context.Context, string, int64) (string, bool, error) {
		resolved = true
		return "<p>secret</p>", true, nil
	}
	if got := view.renderTyped("core/renderlet", "teaser", nil); got != "" || resolved {
		t.Fatalf("renderlet over an input row rendered %q (resolved=%v)", got, resolved)
	}
	if refs, err := view.relationRefs("rel"); err != nil || refs != nil {
		t.Fatalf("relation over an input row = %v, %v", refs, err)
	}
	if !sameEditableType("input", "Input") || !sameEditableType("select", "core/select") || sameEditableType("input", "core/renderlet") {
		t.Fatal("type normalization")
	}
}

func TestBrickTextEditableReportsInvalidData(t *testing.T) {
	view := testView(t, nil, true)
	brick := &BrickDocumentView{view: view, data: map[string]any{"title": make(chan int)}}
	if _, err := brick.input("title"); err == nil {
		t.Fatal("unserializable brick data accepted")
	}
}

func TestBrickCustomEditableUsesNamedPayload(t *testing.T) {
	view := testView(t, nil, true)
	brick := &BrickDocumentView{view: view, data: map[string]any{"title": map[string]any{"text": "Test"}}}
	result, err := brick.custom("input", "title")
	if err != nil || !strings.Contains(string(result), `data-tonkago-brick-storage="object"`) || !strings.Contains(string(result), "Test") {
		t.Fatalf("brick custom = %s, %v", result, err)
	}
}

func TestAssetImagesValidatesExplicitFolderAndAcceptsStringLists(t *testing.T) {
	view := testView(t, nil, false)
	images, err := view.assetImages([]string{"4", "5"})
	if err != nil || len(images) != 2 || !strings.Contains(string(images[0]), "/thumb/thumb/4") {
		t.Fatalf("images = %v, %v", images, err)
	}
	if _, err := view.assetImages(nil, Options{"folderID": true}); err == nil {
		t.Fatal("invalid folder value accepted")
	}
}

func TestBrickLinksUseNamedOrExplicitFlatData(t *testing.T) {
	view := testView(t, nil, true)
	brick := &BrickDocumentView{view: view, data: map[string]any{
		"first":  map[string]any{"label": "First", "target": "/first"},
		"second": map[string]any{"label": "Second", "target": "/second"},
		"label":  "Legacy", "target": "/legacy",
	}}
	for _, spec := range []struct {
		name, target, storage string
		options               Options
	}{
		{"first", "/first", "object", nil},
		{"second", "/second", "object", nil},
		{"label", "/legacy", "flat", Options{"flat": true}},
	} {
		output := string(brick.link(spec.name, spec.options))
		if !strings.Contains(output, spec.target) || !strings.Contains(output, `data-tonkago-brick-storage="`+spec.storage+`"`) {
			t.Fatalf("brick link %s = %s", spec.name, output)
		}
	}
}

func TestAreaRendersExplicitBrickTextEditable(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "text")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(`{"key":"text","fields":[{"name":"body","type":"wysiwyg"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`{{ .Doc.Editable.Wysiwyg "body" (dict "toolbar" (slice "bold")) }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	view := testView(t, editableRows(row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "text", "data": map[string]any{"body": "<p>Alt</p>"}},
	}})), true)
	view.bricks = registry
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-tonkago-editable="body"`, `data-tonkago-type="wysiwyg"`, `data-tonkago-toolbar="[&#34;bold&#34;]"`, "<p>Alt</p>"} {
		if !strings.Contains(string(output), want) {
			t.Fatalf("brick output missing %q: %s", want, output)
		}
	}
}

func TestImageThumbnailOption(t *testing.T) {
	view := testView(t, editableRows(row("teaser_image", "image", map[string]any{"asset_id": "7", "caption": "Alt"})), false)
	image, err := view.image("teaser_image", Options{"thumbnail": "content"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(image)
	if !contains(got, `src="/thumb/content/7"`) {
		t.Fatalf("thumbnail URL missing: %q", got)
	}

	if !contains(got, `alt="Alt"`) {
		t.Fatalf("caption missing: %q", got)
	}

	// Editmode carries the drop hint and the asset id.
	edit := testView(t, editableRows(row("teaser_image", "image", map[string]any{"asset_id": "7"})), true)
	markedHTML, err := edit.image("teaser_image", Options{"title": "Bild hierher ziehen"})
	if err != nil {
		t.Fatal(err)
	}
	marked := string(markedHTML)
	if !contains(marked, `data-tonkago-hint="Bild hierher ziehen"`) || !contains(marked, `data-tonkago-value="7"`) {
		t.Fatalf("editmode image = %q", marked)
	}
}

func TestImageUsesAssetMetadataAndEditableAltOverride(t *testing.T) {
	metadata := json.RawMessage(`{"alt":{"de":"Asset-Alt","en":"Asset alt"},"title":"Asset-Titel"}`)
	newView := func(alt string, editmode bool) *DocumentView {
		view := testView(t, editableRows(row("hero", "image", map[string]any{
			"asset_id": "7", "alt": alt, "link": "/legacy-link", "title": "Legacy-Titel",
		})), editmode)
		view.SetLanguageSupport(LanguageSupport{Language: "de", DefaultLanguage: "en"})
		view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
			return &core.Asset{ID: id, Metadata: metadata}, nil
		})
		return view
	}

	rendered, err := newView("", false).image("hero")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`alt="Asset-Alt"`, `title="Asset-Titel"`} {
		if !strings.Contains(string(rendered), expected) {
			t.Fatalf("asset metadata %q missing from %q", expected, rendered)
		}
	}
	if strings.Contains(string(rendered), `href="/legacy-link"`) {
		t.Fatalf("legacy image link still rendered: %q", rendered)
	}

	override, err := newView("Editable-Alt", true).image("hero")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`alt="Editable-Alt"`,
		`data-tonkago-asset-alt="Asset-Alt"`,
		`data-tonkago-languages="de,en"`,
	} {
		if !strings.Contains(string(override), expected) {
			t.Fatalf("editable alt %q missing from %q", expected, override)
		}
	}
	if strings.Contains(string(override), `title="Legacy-Titel"`) {
		t.Fatalf("legacy title still rendered: %q", override)
	}
}

func TestImageBrickUsesSharedAssetMarkup(t *testing.T) {
	dir := t.TempDir()
	imageDir := filepath.Join(dir, "image")
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest, err := os.ReadFile(filepath.Join(starterBricks(t), "image", "brick.json"))
	if err != nil {
		t.Fatal(err)
	}
	viewTemplate, err := os.ReadFile(filepath.Join(starterBricks(t), "image", "render.html"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imageDir, "brick.json"), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imageDir, "render.html"), viewTemplate, 0o644); err != nil {
		t.Fatal(err)
	}
	bricks, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(row("areas:content", "block", map[string]any{
		"bricks": []any{map[string]any{
			"type": "image",
			"data": map[string]any{"asset_id": "7", "caption": "Bildunterschrift"},
		}},
	})), bricks, types, func(id, thumbnail string) string {
		return "/thumb/" + thumbnail + "/" + id
	}, true, nil)
	view.SetLanguageSupport(LanguageSupport{Language: "de"})
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id, Metadata: json.RawMessage(`{"alt":{"de":"Asset-Alt"},"title":"Asset-Titel"}`)}, nil
	})
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	got := string(output)
	for _, expected := range []string{
		`<figure class="tonkago-editable-image">`,
		`alt="Asset-Alt"`,
		`title="Asset-Titel"`,
		`<figcaption>Bildunterschrift</figcaption>`,
		`data-tonkago-asset-alt="Asset-Alt"`,
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("shared brick image markup missing %q in %q", expected, got)
		}
	}
	if strings.Contains(got, `"asset_alt"`) || strings.Contains(got, `"asset_thumbnail"`) {
		t.Fatalf("derived render metadata leaked into editable payload: %q", got)
	}
}

func TestLinkBrickUsesSharedLinkEditable(t *testing.T) {
	bricks, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(row("areas:content", "block", map[string]any{
		"bricks": []any{map[string]any{
			"type": "link",
			"data": map[string]any{
				"label": "Mehr erfahren", "target": "/kontakt", "window": "_blank",
				"parameters": "source=studio", "anchor": "formular", "title": "Kontakt",
				"accesskey": "k", "rel": "nofollow", "tabindex": "2", "class": "call-to-action",
			},
		}},
	})), bricks, types, func(id, thumbnail string) string {
		return "/thumb/" + thumbnail + "/" + id
	}, true, nil)
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	got := string(output)
	for _, expected := range []string{
		`data-tonkago-editable="label"`,
		`data-tonkago-type="link"`,
		`data-tonkago-value="Mehr erfahren"`,
		`data-tonkago-target="/kontakt"`,
		`href="/kontakt?source=studio#formular"`,
		`target="_blank"`,
		`title="Kontakt"`,
		`rel="nofollow"`,
		`tabindex="2"`,
		`class="tonkago-editable-link tonkago-link call-to-action"`,
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("shared link markup missing %q in %q", expected, got)
		}
	}
}

func TestTextBrickRendersWysiwygMarker(t *testing.T) {
	bricks, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(row("areas:content", "block", map[string]any{
		"bricks": []any{map[string]any{
			"type": "text",
			"data": map[string]any{"text": "<p>Formatierten Text</p>"},
		}},
	})), bricks, types, nil, true, nil)
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	got := string(output)
	// The text brick is a plain textarea (bricks/text/brick.json).
	for _, expected := range []string{
		`data-tonkago-editable="text"`,
		`data-tonkago-type="textarea"`,
		`data-tonkago-value="&lt;p&gt;Formatierten Text&lt;/p&gt;"`,
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("text brick marker missing %q in %q", expected, got)
		}
	}
}

func TestWysiwygBrickRendersSharedWysiwygMarker(t *testing.T) {
	bricks, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	types, err := editablesLoader.LoadEditables("")
	if err != nil {
		t.Fatal(err)
	}
	view := NewDocumentView(context.Background(), editableRows(row("areas:content", "block", map[string]any{
		"bricks": []any{map[string]any{
			"type": "wysiwyg",
			"data": map[string]any{"text": "<p>Formatierter Brick-Text</p>"},
		}},
	})), bricks, types, nil, true, nil)
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	got := string(output)
	for _, expected := range []string{
		`class="tonkago-editable-wysiwyg"`,
		`data-tonkago-editable="text"`,
		`data-tonkago-type="wysiwyg"`,
		`<p>Formatierter Brick-Text</p>`,
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("WYSIWYG brick missing %q in %q", expected, got)
		}
	}
}

func TestStarterTextBricksUseSharedEditables(t *testing.T) {
	bricks, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, editmode := range []bool{false, true} {
		for _, kind := range []string{"headline", "text", "wysiwyg"} {
			t.Run(fmt.Sprintf("%s/editmode=%t", kind, editmode), func(t *testing.T) {
				view := testView(t, editableRows(row("areas:content", "block", map[string]any{
					"bricks": []any{map[string]any{"type": kind, "data": map[string]any{"text": "Gespeicherter Text"}}},
				})), editmode)
				view.bricks = bricks
				output, err := view.area("content")
				if err != nil || !strings.Contains(string(output), "Gespeicherter Text") {
					t.Fatalf("brick output = %q, %v", output, err)
				}
				if strings.Contains(string(output), `data-tonkago-editable="text"`) != editmode {
					t.Fatalf("unexpected edit marker: %s", output)
				}
			})
		}
	}
}

func TestImageRendersResponsivePictureSources(t *testing.T) {
	view := testView(t, editableRows(row("hero", "image", map[string]any{"asset_id": "7"})), false)
	view.SetResponsiveAssetSources(func(context.Context, string, string) (AssetSources, error) {
		return AssetSources{
			SrcSet: "/thumb/large/7?density=1 1x, /thumb/large/7?density=2 2x",
			Sources: []editablesLoader.AssetSource{{Media: "(max-width: 600px)", URL: "/thumb/small/7",
				SrcSet: "/thumb/small/7?density=1 1x, /thumb/small/7?density=2 2x"}},
		}, nil
	})
	eager, err := view.image("hero", Options{"thumbnail": "large", "imgAttributes": map[string]any{"loading": "eager"}})
	if err != nil || !strings.Contains(string(eager), `loading="eager"`) {
		t.Fatal(err, eager)
	}
	image, err := view.image("hero", Options{"thumbnail": "large"})
	if err == nil && !strings.Contains(string(image), `loading="lazy"`) {
		t.Fatal("missing native lazy loading", image)
	}
	if err != nil {
		t.Fatal(err)
	}
	got := string(image)
	for _, expected := range []string{
		"<picture>",
		`<source media="(max-width: 600px)" srcset="/thumb/small/7?density=1 1x, /thumb/small/7?density=2 2x">`,
		`<img src="/thumb/large/7"`,
		`srcset="/thumb/large/7?density=1 1x, /thumb/large/7?density=2 2x"`,
		"</picture>",
	} {
		if !contains(got, expected) {
			t.Fatalf("responsive image missing %q in %q", expected, got)
		}
	}
}

func TestImageCustomHTMLAttributes(t *testing.T) {
	view := testView(t, editableRows(row("hero", "image", map[string]any{"asset_id": "7", "caption": "Bild"})), false)
	result, err := view.image("hero", Options{"thumbnail": "large", "imgAttributes": map[string]any{"class": "hero", "loading": "lazy"}})
	if err != nil || !strings.Contains(string(result), `class="hero"`) || !strings.Contains(string(result), `alt="Bild"`) {
		t.Fatalf("image options = %q, %v", result, err)
	}
	if _, err := view.image("hero", Options{"imgAttributes": map[string]any{"onerror": "alert(1)"}}); err == nil {
		t.Fatal("unsafe image attribute accepted")
	}
}

func TestLinkClassOption(t *testing.T) {
	view := testView(t, editableRows(row("cta_link", "link", map[string]any{"label": "Jetzt starten", "target": "/start"})), false)
	got := string(view.link("cta_link", Options{"class": "btn btn-primary"}))
	if !contains(got, `class="tonkago-editable-link btn btn-primary"`) || !contains(got, `href="/start"`) {
		t.Fatalf("link = %q", got)
	}
	extended := testView(t, editableRows(row("cta_link", "link", map[string]any{
		"label": "Los", "target": "/start", "window": "_blank", "parameters": "?a=1", "anchor": "#top",
		"title": "T", "accesskey": "s", "tabindex": "2", "class": "x",
	})), false)
	got = string(extended.link("cta_link"))
	for _, want := range []string{`href="/start?a=1#top"`, `target="_blank"`, `rel="noopener"`, `title="T"`, `accesskey="s"`, `tabindex="2"`, `class="tonkago-editable-link x"`} {
		if !contains(got, want) {
			t.Fatalf("link %q misses %s", got, want)
		}
	}
	invalid := testView(t, editableRows(row("cta_link", "link", map[string]any{"label": "Los", "target": "/start", "window": "evil", "tabindex": "x", "accesskey": "ab"})), false)
	got = string(invalid.link("cta_link"))
	if contains(got, "target=") || contains(got, "tabindex=") || contains(got, "accesskey=") {
		t.Fatalf("invalid attributes rendered: %q", got)
	}
	edit := testView(t, editableRows(row("cta_link", "link", map[string]any{"label": "Los", "target": `/_tonkago/document/7?a=1&b=2`})), true)
	marker := string(edit.link("cta_link"))
	if !contains(marker, `data-tonkago-value="Los"`) || !contains(marker, `data-tonkago-target="/_tonkago/document/7?a=1&amp;b=2"`) {
		t.Fatalf("link marker = %q", marker)
	}
}

func TestSelectStoreAndValue(t *testing.T) {
	editables := editableRows(row("bg_color", "select", map[string]any{"text": "gray"}))
	edit := testView(t, editables, true)
	store := []any{
		[]any{"white", "Weißer Hintergrund"},
		[]any{"gray", "Grauer Hintergrund"},
	}
	got := string(edit.selectBox("bg_color", Options{"store": store, "defaultValue": "white"}))
	if !contains(got, `data-tonkago-type="select"`) || !contains(got, `<option value="gray" selected>`) {
		t.Fatalf("select editmode = %q", got)
	}
	// Frontend renders nothing; the value is read separately.
	public := testView(t, editables, false)
	if rendered := string(public.selectBox("bg_color", Options{"store": store})); rendered != "" {
		t.Fatalf("public select = %q", rendered)
	}
	if value := public.value("bg_color"); value != "gray" {
		t.Fatalf("value = %v", value)
	}
	// Unset select uses the default value in editmode.
	fresh := testView(t, nil, true)
	if rendered := string(fresh.selectBox("bg_color", Options{"store": store, "defaultValue": "white"})); !contains(rendered, `<option value="white" selected>`) {
		t.Fatalf("default select = %q", rendered)
	}
}

func TestAreaBricksAndMarkers(t *testing.T) {
	view := testView(t, editableRows(
		row("areas:content", "block", map[string]any{"bricks": []any{
			map[string]any{"id": "b1", "type": "headline", "data": map[string]any{"text": "Hallo"}},
		}}),
	), true)
	area, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}

	got := string(area)
	for _, want := range []string{
		`class="tonkago-area" data-area="content"`,
		`class="tonkago-brick" data-brick-type="headline"`,
		"<h2>Hallo</h2>",
	} {
		if !contains(got, want) {
			t.Fatalf("area missing %q in %q", want, got)
		}
	}
	// Public: plain HTML, no markers.
	public := testView(t, view.editablesAsRows(), false)
	area, err = public.area("content")
	if err != nil {
		t.Fatal(err)
	}
	rendered := string(area)
	if contains(rendered, "tonkago-area\"") || contains(rendered, "data-area=") {
		t.Fatalf("public area leaked markers: %q", rendered)
	}
}

func TestAreaBrickIsOneFixedBrick(t *testing.T) {
	stored := editableRows(
		row("areas:hero", "block", map[string]any{"bricks": []any{
			map[string]any{"id": "b0", "type": "text", "data": map[string]any{"text": "Earlier brick"}},
			map[string]any{"id": "b1", "type": "headline", "data": map[string]any{"text": "Hallo"}},
			map[string]any{"id": "b2", "type": "headline", "data": map[string]any{"text": "Second"}},
		}}),
	)
	edit := testView(t, stored, true)
	got, err := edit.areaBrick("hero", "headline", Options{"label": `Title "A"`})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-area="hero" data-area-fixed="headline" data-area-label="Title &#34;A&#34;"`, "<h2>Hallo</h2>"} {
		if !contains(string(got), want) {
			t.Errorf("fixed brick misses %q in %q", want, got)
		}
	}
	if contains(string(got), "Second") || contains(string(got), "Earlier") {
		t.Errorf("more than the fixed brick is shown: %q", got)
	}

	public := testView(t, edit.editablesAsRows(), false)
	if got, err = public.areaBrick("hero", "headline"); err != nil || !contains(string(got), "<h2>Hallo</h2>") || contains(string(got), "tonkago-") {
		t.Errorf("visitors get %q, %v", got, err)
	}

	// Nothing stored: the editor gets an empty brick, visitors nothing.
	empty := testView(t, nil, true)
	if got, err = empty.areaBrick("hero", "headline"); err != nil || !contains(string(got), `class="tonkago-brick" data-brick-type="headline"`) {
		t.Errorf("empty fixed brick = %q, %v", got, err)
	}
	if got, err = testView(t, nil, false).areaBrick("hero", "headline"); err != nil || got != "" {
		t.Errorf("visitors get an empty brick: %q, %v", got, err)
	}
	if _, err = empty.areaBrick("hero", ""); err == nil {
		t.Error("a fixed brick without a key was accepted")
	}
}

func TestAreaResolvesBrickAssetFolder(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "gallery")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(`{"key":"gallery","fields":[{"name":"asset_ids","type":"assetlist"}],"settings":[{"name":"folder_id","type":"asset_folder"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`{{range .Doc.Asset.Images .asset_ids (dict "folderID" .folder_id)}}{{.}}{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	data := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"id": "a", "type": "gallery", "data": map[string]any{"folder_id": "10", "asset_ids": []any{"99"}}},
	}})
	view := NewDocumentView(context.Background(), []core.DocumentEditable{data}, registry, nil, func(id, _ string) string { return "/asset/" + id }, false, nil)
	view.ctx = FailOnBrickError(view.ctx)
	if _, err := view.area("content"); err == nil {
		t.Fatal("folder lookup must be configured")
	}
	view.SetAssetFolderImages(func(_ context.Context, id int64) ([]int64, error) {
		if id != 10 {
			t.Fatalf("folder ID = %d", id)
		}
		return []int64{12, 13}, nil
	})
	output, err := view.area("content")
	if err != nil || !strings.Contains(string(output), `/asset/12`) || !strings.Contains(string(output), `/asset/13`) || strings.Contains(string(output), `/asset/99`) {
		t.Fatalf("folder render = %q, %v", output, err)
	}
	lookupErr := errors.New("folder unavailable")
	view.SetAssetFolderImages(func(context.Context, int64) ([]int64, error) { return nil, lookupErr })
	if _, err := view.area("content"); !errors.Is(err, lookupErr) {
		t.Fatalf("folder error = %v", err)
	}
	data = row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "gallery", "data": map[string]any{"asset_ids": []any{"99"}}},
	}})
	view.editables[data.Name] = data
	output, err = view.area("content")
	if err != nil || !strings.Contains(string(output), `/asset/99`) {
		t.Fatalf("legacy gallery = %q, %v", output, err)
	}
}

func TestRealGalleryBrickRendersAssetList(t *testing.T) {
	registry, err := editablesLoader.LoadAreaBricks(starterBricks(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	data := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"id": "g", "type": "gallery", "data": map[string]any{"asset_ids": []any{"21", "22"}}},
	}})
	view := NewDocumentView(context.Background(), []core.DocumentEditable{data}, registry, nil, func(id, preset string) string {
		return "/thumb/" + preset + "/" + id
	}, false, nil)
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id}, nil
	})
	output, err := view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "/21") || !strings.Contains(string(output), "/22") {
		t.Fatalf("gallery output = %q", output)
	}

	// Folder mode: all images directly inside the configured folder.
	data = row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"id": "g", "type": "gallery", "data": map[string]any{"folder_id": "10"}},
	}})
	view = NewDocumentView(context.Background(), []core.DocumentEditable{data}, registry, nil, func(id, preset string) string {
		return "/thumb/" + preset + "/" + id
	}, false, nil)
	view.SetAssetLookup(func(_ context.Context, id int64) (*core.Asset, error) {
		return &core.Asset{ID: id}, nil
	})
	view.SetAssetFolderImages(func(_ context.Context, id int64) ([]int64, error) {
		if id != 10 {
			t.Fatalf("folder ID = %d", id)
		}
		return []int64{21, 22}, nil
	})
	output, err = view.area("content")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "/21") || !strings.Contains(string(output), "/22") {
		t.Fatalf("folder gallery output = %q", output)
	}
}

func TestAreaUsesBrickThumbnailSetting(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "gallery")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "brick.json"), []byte(`{"key":"gallery","fields":[{"name":"asset_ids","type":"assetlist"}],"settings":[{"name":"thumbnail","type":"thumbnail"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "render.html"), []byte(`{{range .Doc.Asset.Images .asset_ids (dict "thumbnail" .thumbnail)}}{{.}}{{end}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := editablesLoader.LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	data := row("areas:content", "block", map[string]any{"bricks": []any{
		map[string]any{"type": "gallery", "data": map[string]any{"asset_ids": "7,8", "thumbnail": "hero"}},
	}})
	view := NewDocumentView(context.Background(), []core.DocumentEditable{data}, registry, nil, func(id, preset string) string {
		return "/thumb/" + preset + "/" + id
	}, false, nil)
	view.SetResponsiveAssetSources(func(_ context.Context, id, preset string) (AssetSources, error) {
		if preset != "hero" {
			t.Fatalf("unexpected preset %q", preset)
		}
		return AssetSources{Sources: []editablesLoader.AssetSource{{Media: "(max-width: 600px)", URL: "/small/" + id}}}, nil
	})
	output, err := view.area("content")
	if err != nil || !strings.Contains(string(output), `src="/thumb/hero/7"`) ||
		!strings.Contains(string(output), `src="/thumb/hero/8"`) ||
		!strings.Contains(string(output), `<source media="(max-width: 600px)"`) {
		t.Fatalf("gallery output = %q, %v", output, err)
	}
}

func TestLegacyDoubleEncodedRows(t *testing.T) {
	view := testView(t, editableRows(core.DocumentEditable{
		Name: "headline",
		Type: "input",
		Data: json.RawMessage(`"{\"text\":{\"escaped\":false}}".replace`),
	}), false)
	_ = view // broken legacy rows render empty without panicking

	double, _ := json.Marshal(`{"text":"Alt"}`)
	view2 := testView(t, editableRows(core.DocumentEditable{Name: "headline", Type: "input", Data: double}), false)
	if got := string(view2.input("headline")); !contains(got, "Alt") {
		t.Fatalf("legacy input = %q", got)
	}
}

func (v *DocumentView) editablesAsRows() []core.DocumentEditable {
	rows := make([]core.DocumentEditable, 0, len(v.editables))
	for _, editable := range v.editables {
		rows = append(rows, editable)
	}
	return rows
}

func contains(haystack, needle string) bool {
	return strings.Contains(haystack, needle)
}

func starterBricks(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("TONKAGO_TEST_BRICKS"); dir != "" {
		return dir
	}
	if dir := os.Getenv("TONKAGO_TEST_BRICKS_DIR"); dir != "" {
		return dir
	}
	dir := filepath.Join("..", "..", "..", "TonkaGoBricks")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Skip("set TONKAGO_TEST_BRICKS for the external brick suite")
	}
	return dir
}
