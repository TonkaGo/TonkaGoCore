package admin_test

// Files of properties and selected folders: only what a page really
// outputs can be opened.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
	"github.com/TonkaGo/TonkaGoCore/site"
)

func TestPropertyAndFolderFilesOpenThroughRenderedLinks(t *testing.T) {
	_, auth, db, state := testState(t)
	access := core.UserAccess{IsAdmin: true}
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := db.Queries()
	state.ElementExtras = service.NewElementExtrasService(store.NewElementExtras(q, store.NewDocuments(db.Pool, q), store.NewAssets(db.Pool, q), store.NewObjects(db.Pool, q)), nil)
	folder := func(name string) int64 {
		t.Helper()
		created, err := state.Assets.CreateFolder(db.Ctx, access, user.ID, nil, name)
		check(err)
		return created.ID
	}
	shade := uint8(0)
	upload := func(parent *int64, name string) int64 {
		t.Helper()
		shade++
		picture := image.NewRGBA(image.Rect(0, 0, 8, 8))
		picture.Set(1, 1, color.RGBA{R: shade, A: 255})
		var content bytes.Buffer
		check(png.Encode(&content, picture))
		asset, err := state.Assets.Upload(db.Ctx, access, user.ID, parent, name, &content)
		check(err)
		return asset.ID
	}
	_, err = state.Thumbnails.Create(db.Ctx, access, core.ThumbnailConfig{
		Name: "card", Width: 4, Height: 4, Mode: core.ThumbnailModeStretch, Format: core.ThumbnailFormatPng, Quality: 82, HighResolution: 1,
	})
	check(err)
	photos, selected, private := folder("photos"), folder("selected"), folder("private")
	background, hidden := upload(nil, "background.png"), upload(nil, "hidden.png")
	controllerImage := upload(nil, "controller.png")
	photo, picked, secret := upload(&photos, "photo.png"), upload(&selected, "picked.png"), upload(&private, "secret.png")

	page := func(parent int64, key string) core.Document {
		t.Helper()
		document, err := state.Documents.Create(db.Ctx, access, user.ID, core.NewDocument{SiteID: 1, ParentID: &parent, Key: key, Type: core.DocumentTypeDocument, Language: "de"})
		check(err)
		return document
	}
	property := func(document core.Document, key string, asset int64, inheritable bool) {
		t.Helper()
		check(state.ElementExtras.SetProperty(db.Ctx, access, core.ElementKindDocument, document.ID, document.Path,
			core.ElementProperty{Key: key, Type: "asset", Data: fmt.Sprint(asset), Inheritable: inheritable}))
	}
	// The container stays offline, its page inherits the properties.
	container := page(1, "container")
	home := page(container.ID, "home")
	property(container, "background", background, true)
	property(container, "photos", photos, true)
	property(container, "hidden", hidden, false)
	property(home, "controller", controllerImage, false)

	templates, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html": &fstest.MapFile{Data: []byte(`{{ with .Doc.Property "background" }}{{ if .Path }}{{ $.Doc.Asset.Image .ID "card" }}{{ end }}{{ end }}{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{ define "content" }}` +
			`{{ range (.Doc.Property "photos").Children }}{{ $.Doc.Asset.Image .ID "card" }}{{ end }}` +
			`{{ range .Doc.Asset.Children ` + fmt.Sprint(selected) + ` "image" }}{{ $.Doc.Asset.Image .ID "card" }}{{ end }}` +
			`{{ range .Doc.Asset.Children ` + fmt.Sprint(private) + ` "image" }}{{ $.Doc.Asset.Image .ID "card" }}{{ end }}` +
			`<a class="hidden" href="{{ .Doc.Asset.URL ` + fmt.Sprint(hidden) + ` }}">x</a><a class="controller" href="{{ .Controller.Image }}">x</a>{{ end }}`)},
	}, "")
	check(err)
	state.DocumentControllers, err = site.NewRegistry([]site.Registration{{
		Template: "site/documents/default.html",
		Controller: func(_ context.Context, request site.DocumentRequest) (map[string]any, error) {
			return map[string]any{"Image": request.AssetURL(controllerImage)}, nil
		},
	}})
	check(err)
	handler := web.Router(state, render.NewThemeResolverFromEngine(templates))
	publish := func() {
		t.Helper()
		_, err := state.Documents.Publish(db.Ctx, access, user.ID, home.ID, []core.DocumentEditable{{Name: "gallery", Type: "gallery", Data: json.RawMessage(fmt.Sprintf(`{"asset_ids":[],"folder_id":"%d"}`, selected))}})
		check(err)
	}
	publish()
	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil))
		return recorder
	}
	html := func() string {
		t.Helper()
		recorder := get("/container/home")
		if recorder.Code != http.StatusOK {
			t.Fatalf("page = %d: %s", recorder.Code, recorder.Body.String())
		}
		return strings.ReplaceAll(recorder.Body.String(), "&amp;", "&")
	}
	output := html()
	links := map[string]string{}
	for name, id := range map[string]int64{"inherited property": background, "folder property": photo, "selected folder": picked} {
		link := regexp.MustCompile(fmt.Sprintf(`/thumb/card/%d\?s=[0-9a-f]+`, id)).FindString(output)
		if link == "" {
			t.Fatalf("%s: no signed link in %s", name, output)
		}
		links[name] = link
		if code := get(fmt.Sprintf("/thumb/card/%d", id)).Code; code != http.StatusNotFound {
			t.Errorf("%s: guessed address = %d, want 404", name, code)
		}
		if code := get(strings.Replace(link, "/thumb/card/", "/asset/", 1)).Code; code != http.StatusNotFound {
			t.Errorf("%s: original with the signature of the thumbnail = %d, want 404", name, code)
		}
	}
	links["controller"] = regexp.MustCompile(`class="controller" href="([^"]+)"`).FindStringSubmatch(output)[1]
	for name, link := range links {
		if code := get(link).Code; code != http.StatusOK {
			t.Errorf("%s: %s = %d, want 200", name, link, code)
		}
	}
	// Not inherited and not public: the link of the page does not open it.
	if link := regexp.MustCompile(`class="hidden" href="([^"]+)"`).FindStringSubmatch(output)[1]; get(link).Code != http.StatusNotFound {
		t.Errorf("own property of an offline page must stay closed: %s", link)
	}
	if strings.Contains(output, fmt.Sprintf("/%d", secret)) {
		t.Errorf("files of an unused folder must not be listed: %s", output)
	}

	// Without the property the old link closes and the page changes.
	check(state.ElementExtras.DeleteProperty(db.Ctx, access, core.ElementKindDocument, container.ID, container.Path, "background"))
	if code := get(links["inherited property"]).Code; code != http.StatusNotFound {
		t.Errorf("removed property = %d, want 404", code)
	}
	if strings.Contains(html(), fmt.Sprintf("/thumb/card/%d", background)) {
		t.Error("page still shows the removed background")
	}
	// Offline pages take their files with them.
	_, err = state.Documents.Unpublish(db.Ctx, access, user.ID, home.ID)
	check(err)
	for name, link := range links {
		if code := get(link).Code; code != http.StatusNotFound {
			t.Errorf("offline page, %s = %d, want 404", name, code)
		}
	}
}

func TestPageFilesNeedViewRightsOfTheEditor(t *testing.T) {
	_, auth, db, state := testState(t)
	admin := core.UserAccess{IsAdmin: true}
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	folder, err := state.Assets.CreateFolder(db.Ctx, admin, user.ID, nil, "photos")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.Assets.Upload(db.Ctx, admin, user.ID, &folder.ID, "hidden.pdf", strings.NewReader("%PDF-1.4\nx\n%%EOF\n")); err != nil {
		t.Fatal(err)
	}
	visible := core.WorkspaceGrant{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/photos", Rights: core.PathRights{View: true, List: true}}
	hidden := core.WorkspaceGrant{RoleID: 1, ElementType: core.ElementAsset, PathPrefix: "/photos/hidden.pdf"}
	if err := state.Assets.RequireVisibleFolder(db.Ctx, core.UserAccess{Workspaces: []core.WorkspaceGrant{visible}}, folder); err != nil {
		t.Errorf("visible folder refused: %v", err)
	}
	if err := state.Assets.RequireVisibleFolder(db.Ctx, core.UserAccess{Workspaces: []core.WorkspaceGrant{visible, hidden}}, folder); err == nil {
		t.Error("a folder with a hidden file must be refused")
	}
}
