package service

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestAbsoluteURLUsesMainDomain(t *testing.T) {
	shop := &core.Site{Domains: []string{"shop.example", "shop.example.ch"}}
	local := &core.Site{Domains: []string{"localhost"}}
	cases := []struct {
		name string
		site *core.Site
		path string
		want string
	}{
		{"main domain", shop, "/ziel", "https://shop.example/ziel"},
		{"localhost is http", local, "/ziel", "http://localhost/ziel"},
		{"no site stays relative", nil, "/ziel", "/ziel"},
		{"site without domain stays relative", &core.Site{}, "/ziel", "/ziel"},
		{"absolute input unchanged", shop, "https://other.example/x", "https://other.example/x"},
	}
	for _, c := range cases {
		if got := absoluteURL(c.site, c.path); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// Mail links use the domain of the site that defines the target page: the
// stored hrefs are relative after save, the mail body gets the absolute URL.
func TestMailLinksAreAbsoluteOnTheSiteDomain(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	documentStore := store.NewDocuments(db.Pool, db.Queries())
	documents := NewDocumentService(documentStore, store.NewVersions(db.Queries()))

	site, err := documentStore.CreateSite(ctx, core.Site{
		Key: "shop", Name: "Shop", DefaultLanguage: "de",
		Domains: []string{"shop.example", "shop.example.ch"},
	})
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	root, err := documentStore.Create(ctx, core.NewDocument{
		SiteID: site.ID, Key: "shop", Path: "/shop", Type: core.DocumentTypeDocument,
		Template: "site/documents/default.html", Language: "de",
	})
	if err != nil {
		t.Fatalf("create root: %v", err)
	}
	site.RootDocumentID = &root.ID
	if _, err := documentStore.UpdateSite(ctx, site); err != nil {
		t.Fatalf("update site: %v", err)
	}
	rootID := root.ID
	target, err := documentStore.Create(ctx, core.NewDocument{
		SiteID: site.ID, ParentID: &rootID, Key: "ziel", Path: "/shop/ziel",
		Type: core.DocumentTypeDocument, Template: "site/documents/default.html", Language: "de",
	})
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	if _, err := documentStore.SetPublished(ctx, target.ID, true); err != nil {
		t.Fatalf("publish target: %v", err)
	}
	mail, err := documentStore.Create(ctx, core.NewDocument{
		SiteID: site.ID, ParentID: &rootID, Key: "mail", Path: "/shop/mail",
		Type: core.DocumentTypeEmail, Template: "site/documents/default.html", Language: "de",
	})
	if err != nil {
		t.Fatalf("create mail: %v", err)
	}
	editables := []core.DocumentEditable{{
		Name: "text", Type: "wysiwyg",
		Data: json.RawMessage(`{"text":"<p><a data-ref=\"document:` + strconv.FormatInt(target.ID, 10) + `\" href=\"\">Zum Ziel</a></p>"}`),
	}}
	// The save path normalizes first: the stored href is relative to the site.
	if err := documents.normalizeReferences(ctx, mail.ID, editables); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if err := documentStore.ReplaceEditablesLive(ctx, mail.ID, editables); err != nil {
		t.Fatalf("store editables: %v", err)
	}
	published, err := documentStore.SetPublished(ctx, mail.ID, true)
	if err != nil {
		t.Fatalf("publish mail: %v", err)
	}
	body, err := documents.EmailBody(ctx, &published)
	if err != nil {
		t.Fatalf("email body: %v", err)
	}
	var payload struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body[0].Data, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !strings.Contains(payload.Text, `href="https://shop.example/ziel"`) {
		t.Fatalf("mail link not absolute on the site domain: %s", payload.Text)
	}
}
