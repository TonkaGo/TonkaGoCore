package service_test

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestListTaggedChildren(t *testing.T) {
	db := dbtest.New(t)
	user, err := service.NewAuthService(store.NewUsers(db.Queries()), store.NewAccess(db.Queries())).
		CreateUser(db.Ctx, "editor", "editor@example.com", "Korrekt-Pferd-42-Batterie!", "Editor", false)
	if err != nil {
		t.Fatal(err)
	}
	documents := service.NewDocumentService(store.NewDocuments(db.Pool, db.Queries()), store.NewVersions(db.Queries()))
	sites, err := documents.ListSites(db.Ctx)
	if err != nil || len(sites) == 0 {
		t.Fatalf("list sites: %v", err)
	}
	parent := mustDocument(t, documents, sites[0].ID, user.ID, nil, "tagged", core.DocumentTypeFolder)
	first := mustDocument(t, documents, sites[0].ID, user.ID, &parent.ID, "first", core.DocumentTypeDocument)
	second := mustDocument(t, documents, sites[0].ID, user.ID, &parent.ID, "second", core.DocumentTypeDocument)
	var tag int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO tags (name) VALUES ('summer') RETURNING id`).Scan(&tag); err != nil {
		t.Fatal(err)
	}
	// The same id with another kind is a different element.
	if _, err := db.Pool.Exec(db.Ctx, `INSERT INTO element_tags (element_kind, element_id, tag_id) VALUES ('document', $1, $3), ('asset', $2, $3)`, first.ID, second.ID, tag); err != nil {
		t.Fatal(err)
	}
	children, err := documents.ListTaggedChildren(db.Ctx, adminAccess(), parent.ID, tag)
	if err != nil || len(children) != 1 || children[0].ID != first.ID {
		t.Fatalf("tagged children = %v, %v", children, err)
	}
	if _, err := documents.ListTaggedChildren(db.Ctx, noAccess(), parent.ID, tag); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("tagged children without rights = %v", err)
	}
}
