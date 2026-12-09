package service

import (
	"fmt"
	"testing"

	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestEmbeddedEditableDependenciesCoverLiveAndDraft(t *testing.T) {
	db := dbtest.New(t)
	var pageID, snippetID, videoID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'embedded-page','/embedded-page','page') RETURNING id`).Scan(&pageID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO documents (site_id,key,path,type) VALUES (1,'embedded-snippet','/embedded-snippet','snippet') RETURNING id`).Scan(&snippetID); err != nil {
		t.Fatal(err)
	}
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO assets (filename,path,type,mime_type) VALUES ('movie.webm','/movie.webm','video','video/webm') RETURNING id`).Scan(&videoID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"document_editables", "document_editables_draft"} {
		if _, err := db.Pool.Exec(db.Ctx, fmt.Sprintf(`INSERT INTO %s (document_id,name,type,data) VALUES ($1,'movie','core/video',jsonb_build_object('asset_id',$2::text))`, table), pageID, fmt.Sprint(videoID)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(db.Ctx, fmt.Sprintf(`INSERT INTO %s (document_id,name,type,data) VALUES ($1,'snippet','core/snippet',jsonb_build_object('document_id',$2::text))`, table), pageID, fmt.Sprint(snippetID)); err != nil {
			t.Fatal(err)
		}
	}

	assetRefs, err := db.Queries().DependencyDocumentEditableAssetRefs(db.Ctx, pageID)
	if err != nil || len(assetRefs) != 2 {
		t.Fatalf("video refs: %#v, %v", assetRefs, err)
	}
	videoDependents, err := db.Queries().DependencyRequiredByEditables(db.Ctx, fmt.Sprint(videoID))
	if err != nil || len(videoDependents) != 1 || videoDependents[0].ID != pageID || videoDependents[0].Name != "movie" {
		t.Fatalf("video dependents: %+v, %v", videoDependents, err)
	}
	snippets, err := db.Queries().DependencyEditableSnippetsRequires(db.Ctx, pageID)
	if err != nil || len(snippets) != 1 || snippets[0] != snippetID {
		t.Fatalf("snippet references: %+v, %v", snippets, err)
	}
	snippetDependents, err := db.Queries().DependencyEditableSnippetsRequiredBy(db.Ctx, fmt.Sprint(snippetID))
	if err != nil || len(snippetDependents) != 1 || snippetDependents[0].ID != pageID || snippetDependents[0].Name != "snippet" {
		t.Fatalf("snippet dependents: %+v, %v", snippetDependents, err)
	}
}
