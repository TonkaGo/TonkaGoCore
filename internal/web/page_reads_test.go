package web

import (
	"context"
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestPageReads(t *testing.T) {
	db := dbtest.New(t)
	ctx := db.Ctx
	q := db.Queries()
	docs := store.NewDocuments(db.Pool, q)
	assets := store.NewAssets(db.Pool, q)
	objects := store.NewObjects(db.Pool, q)
	s := SiteRenderer{State: &service.AppState{
		Documents:  service.NewDocumentService(docs, store.NewVersions(q)),
		Assets:     service.NewAssetService(assets, nil, nil),
		Objects:    service.NewObjectService(objects, nil, store.NewObjectClasses(q)),
		Thumbnails: service.NewThumbnailConfigService(store.NewThumbnailConfigs(q)),
	}}
	var id int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO documents(site_id,key,path,type,published) VALUES(1,'read','/read','document',true) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var aid int64
	if err := db.Pool.QueryRow(ctx, `INSERT INTO assets(filename,path,type) VALUES('image.png','/image.png','image') RETURNING id`).Scan(&aid); err != nil {
		t.Fatal(err)
	}
	r := s.newPageReads()
	read := func() {
		if doc, err := r.document(ctx, id); err != nil || doc == nil {
			t.Fatal(doc, err)
		}
		if doc, err := r.byPath(ctx, "/read"); err != nil || doc == nil {
			t.Fatal(doc, err)
		}
		if a, err := r.asset(ctx, aid); err != nil || a == nil {
			t.Fatal(a, err)
		}
		if _, err := r.thumbnail(ctx, "thumb"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.editables(ctx, id); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ObjectForTemplate(ctx, nil, "/missing"); err != nil {
			t.Fatal(err)
		}
	}
	mark := db.Pool.Stat().AcquireCount()
	read()
	t.Logf("first pass: %d acquisitions", db.Pool.Stat().AcquireCount()-mark)
	mark = db.Pool.Stat().AcquireCount()
	read()
	if n := db.Pool.Stat().AcquireCount() - mark; n != 0 {
		t.Fatalf("repeated lookups needed %d acquisitions", n)
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE documents SET published=false WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	next := s.newPageReads()
	if d, err := next.document(ctx, id); err != nil || d != nil {
		t.Fatal("unpublished page returned by ID", err)
	}
	if d, err := next.byPath(ctx, "/read"); err != nil || d != nil {
		t.Fatal("unpublished page returned by path", err)
	}
}

func TestPageLookupRetries(t *testing.T) {
	calls := 0
	lookup := render.PageLookup(func(_ context.Context, k int) (int, error) {
		calls++
		if calls == 1 {
			return 0, errors.New("temporary failure")
		}
		return k, nil
	})
	ctx := t.Context()
	if _, err := lookup(ctx, 1); err == nil {
		t.Fatal("missing error")
	}
	for i := 1; i <= 129; i++ {
		if v, err := lookup(ctx, i); err != nil || v != i {
			t.Fatal(v, err)
		}
	}
	_, _ = lookup(ctx, 1)
	_, _ = lookup(ctx, 129)
	if calls != 131 {
		t.Fatal(calls)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := lookup(cancelled, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
