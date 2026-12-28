package admin_test

// Files of data objects: only what a page really outputs can be opened.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/admin"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestObjectFilesOpenOnlyThroughRenderedLinks(t *testing.T) {
	_, auth, db, state := testState(t)
	access := core.UserAccess{IsAdmin: true}
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	upload := func(name string, content []byte) int64 {
		t.Helper()
		asset, err := state.Assets.Upload(db.Ctx, access, user.ID, nil, name, bytes.NewReader(content))
		if err != nil {
			t.Fatal(err)
		}
		return asset.ID
	}
	imageID := upload("product.png", picture.Bytes())
	manualID := upload("manual.pdf", []byte("%PDF-1.4\nmanual\n%%EOF\n"))
	internalID := upload("calculation.pdf", []byte("%PDF-1.4\ninternal\n%%EOF\n"))
	unusedID := upload("unused.pdf", []byte("%PDF-1.4\nunused\n%%EOF\n"))
	pageImageID := upload("page.png", append(picture.Bytes(), 0))
	linkedImageID := upload("linked.png", append(picture.Bytes(), 0, 0))
	textImageID := upload("text.png", append(picture.Bytes(), 0, 0, 0))
	vectorID := upload("logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>`))
	for _, name := range []string{"card", "big"} {
		if _, err := state.Thumbnails.Create(db.Ctx, access, core.ThumbnailConfig{
			Name: name, Width: 4, Height: 4, Mode: core.ThumbnailModeStretch, Format: core.ThumbnailFormatPng, Quality: 82, HighResolution: 1,
			Responsive: []core.ThumbnailResponsiveVariant{{Media: "(max-width: 600px)", Width: 2, Height: 2}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	class, err := state.Classes.Create(db.Ctx, access, "Product", "Product", []byte(`{"fields":[
		{"name":"image","type":"asset"},{"name":"manual","type":"asset"},{"name":"internal","type":"asset"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	state.Objects.SetRelationTargets(store.NewAssets(db.Pool, db.Queries()), store.NewDocuments(db.Pool, db.Queries()))
	number := func(id int64) json.Number { return json.Number(fmt.Sprint(id)) }
	product, err := state.Objects.CreateObject(db.Ctx, access, user.ID, nil, "lamp", "Product",
		map[string]any{"image": number(imageID), "manual": number(manualID), "internal": number(internalID)}, 0)
	if err != nil {
		t.Fatal(err)
	}

	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html": &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}{{ range .Controller.Products }}` +
			`<div class="card">{{ $.Doc.Asset.Image .Data.image "card" }}</div>{{ end }}` +
			`<a class="manual" href="{{ .Controller.Manual }}">x</a><a class="unused" href="{{ .Doc.Asset.URL ` + fmt.Sprint(unusedID) + ` }}">x</a>` +
			`<a class="template" href="{{ .Doc.Asset.URL ` + fmt.Sprint(manualID) + ` }}">x</a><i>{{ .Doc.Asset.URL "" }}</i>` +
			`<div class="page">{{ .Doc.Asset.Image ` + fmt.Sprint(pageImageID) + ` "card" }}</div>` +
			`<a class="original" href="{{ .Doc.Asset.URL ` + fmt.Sprint(pageImageID) + ` }}">x</a>` +
			`<a class="tree" href="{{ (.Doc.Tree.Assets.ByID ` + fmt.Sprint(pageImageID) + `).URL }}">x</a>` +
			`<a class="vector" href="{{ .Doc.Asset.URL ` + fmt.Sprint(vectorID) + ` }}">x</a>{{ end }}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template: "site/documents/default.html",
		Controller: func(ctx context.Context, request site.DocumentRequest) (map[string]any, error) {
			list, err := request.Objects.List(ctx, site.ObjectFilter{ClassKey: class.Key})
			if err != nil {
				return nil, err
			}
			result := map[string]any{"Products": list.Items, "Manual": ""}
			if len(list.Items) > 0 {
				// Opened by the controller, but not handed out.
				_ = list.Items[0].Data["internal"]
				result["Manual"] = request.AssetURL(list.Items[0].Data["manual"])
			}
			return result, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	handler := http.NewServeMux()
	handler.Handle("/admin/", admin.Router(state, render.NewThemeResolverFromEngine(templates)))
	handler.Handle("/", web.Router(state, render.NewThemeResolverFromEngine(templates)))
	cookie, token := loggedInAPISession(t, handler)
	code, body := apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents", token,
		map[string]any{"site_id": 1, "parent_id": 1, "key": "products", "type": "document", "language": "de"})
	if code != http.StatusCreated {
		t.Fatalf("create = %d: %v", code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	code, body = apiRequest(t, handler, cookie, http.MethodPost, "/admin/api/v1/documents/"+itoa(id)+"/publish", token,
		map[string]any{"editables": []any{
			map[string]any{"name": "hero", "type": "image", "data": map[string]any{"asset_id": pageImageID}},
			map[string]any{"name": "photos", "type": "gallery", "data": map[string]any{"asset_ids": []any{pageImageID, linkedImageID, textImageID, vectorID}}},
			map[string]any{"name": "download", "type": "link", "data": map[string]any{"href": fmt.Sprintf("/asset/%d", linkedImageID)}},
			map[string]any{"name": "text", "type": "wysiwyg", "data": map[string]any{"value": fmt.Sprintf(`<p><a href="/asset/%d">x</a></p>`, textImageID)}},
		}})
	if code != http.StatusOK {
		t.Fatalf("publish = %d: %v", code, body)
	}
	code, body = apiRequest(t, handler, cookie, http.MethodPut, "/admin/api/v1/sites/1", token,
		map[string]any{"root_document_id": id, "domains": []string{"shop.example"}})
	if code != http.StatusOK {
		t.Fatalf("site = %d: %v", code, body)
	}
	status := func(path string) int {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://shop.example"+path, nil))
		return recorder.Code
	}
	page := func() string {
		t.Helper()
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://shop.example/", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("page = %d: %s", recorder.Code, recorder.Body.String())
		}
		return strings.ReplaceAll(recorder.Body.String(), "&amp;", "&")
	}
	find := func(html, pattern string) string {
		t.Helper()
		match := regexp.MustCompile(pattern).FindStringSubmatch(html)
		if match == nil {
			t.Fatalf("%s not found in %s", pattern, html)
		}
		return match[1]
	}

	published, err := state.Objects.Publish(db.Ctx, access, user.ID, product.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	html := page()
	thumb := find(html, `(/thumb/card/`+fmt.Sprint(imageID)+`\?s=[0-9a-f]+)"`)
	signature := thumb[strings.Index(thumb, "?"):]
	variant := find(html, `(/thumb/card/`+fmt.Sprint(imageID)+`\?s=[0-9a-f]+&variant=0[^" ,]*)`)
	manual := find(html, `class="manual" href="([^"]+)"`)
	for _, path := range []string{thumb, variant, thumb + "&density=2", manual} {
		if code := status(path); code != http.StatusOK {
			t.Errorf("rendered link %s = %d, want 200", path, code)
		}
	}
	if template := find(html, `class="template" href="([^"]+)"`); template != manual {
		t.Errorf("template link %q, controller link %q", template, manual)
	}
	if !strings.Contains(html, "<i></i>") {
		t.Errorf("empty value must give an empty address: %s", html)
	}
	// Files of documents keep the plain address.
	if !strings.Contains(html, fmt.Sprintf(`"/thumb/card/%d"`, pageImageID)) || status(fmt.Sprintf("/thumb/card/%d", pageImageID)) != http.StatusOK {
		t.Errorf("document image needs no signature: %s", html)
	}
	if strings.Contains(html, fmt.Sprintf("/%d?", internalID)) {
		t.Errorf("the page must not mention the internal file: %s", html)
	}

	// Showing an image releases its thumbnails. The original opens through
	// an address of the page or a link in the content.
	original := find(html, `class="original" href="([^"]+)"`)
	if tree := find(html, `class="tree" href="([^"]+)"`); tree != original || !strings.Contains(original, "?s=") {
		t.Errorf("original of a document image: template %q, tree %q", original, tree)
	}
	if vector := find(html, `class="vector" href="([^"]+)"`); vector != fmt.Sprintf("/asset/%d", vectorID) {
		t.Errorf("SVG address = %q, want it plain", vector)
	}
	for _, path := range []string{
		original, fmt.Sprintf("/asset/%d", linkedImageID), fmt.Sprintf("/asset/%d", textImageID), fmt.Sprintf("/asset/%d", vectorID),
	} {
		if code := status(path); code != http.StatusOK {
			t.Errorf("linked original %s = %d, want 200", path, code)
		}
	}

	manualSignature := manual[strings.Index(manual, "?"):]
	for name, path := range map[string]string{
		"guessed image":                     fmt.Sprintf("/thumb/card/%d", imageID),
		"guessed original":                  fmt.Sprintf("/asset/%d", imageID),
		"guessed original, page image":      fmt.Sprintf("/asset/%d", pageImageID),
		"wrong signature, page image":       fmt.Sprintf("/asset/%d%s", pageImageID, manualSignature),
		"guessed internal file":             fmt.Sprintf("/asset/%d", internalID),
		"wrong signature":                   fmt.Sprintf("/asset/%d?s=00000000000000000000000000000000", manualID),
		"thumbnail signature, original":     fmt.Sprintf("/asset/%d%s", imageID, signature),
		"thumbnail signature, other config": fmt.Sprintf("/thumb/big/%d%s", imageID, signature),
		"thumbnail signature, video route":  fmt.Sprintf("/video-thumb/card/%d%s", imageID, signature),
		"manual signature, internal file":   fmt.Sprintf("/asset/%d%s", internalID, manualSignature),
		"signed file nobody uses":           find(html, `class="unused" href="([^"]+)"`),
	} {
		if code := status(path); code != http.StatusNotFound {
			t.Errorf("%s: %s = %d, want 404", name, path, code)
		}
	}

	// Offline objects take their files with them.
	if _, err := state.Objects.Unpublish(db.Ctx, access, user.ID, product.ID, published.Version); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{thumb, manual} {
		if code := status(path); code != http.StatusNotFound {
			t.Errorf("offline object: %s = %d, want 404", path, code)
		}
	}
}
