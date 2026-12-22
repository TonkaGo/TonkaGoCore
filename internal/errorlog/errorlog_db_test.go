package errorlog

import (
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestRecorderGroupsAndKeepsEntries(t *testing.T) {
	db := dbtest.New(t)
	recorder := New()
	logger := slog.New(recorder.Handler())
	fail := func(id int, bundle string) { logger.Error("render failed", "document_id", id, "bundle", bundle) }
	for id := range 3 {
		fail(id, "shop")
	}
	fail(9, "seo")
	logger.Warn("slow answer")
	logger.Info("not a problem")
	if err := recorder.Flush(db.Ctx); err != nil || len(recorder.pending) != 3 {
		t.Fatalf("without a database entries stay: %d %v", len(recorder.pending), err)
	}
	recorder.Start(db.Pool)()
	fail(77, "shop")
	entries, err := recorder.List(db.Ctx, Filter{})
	if err != nil || len(entries) != 3 {
		t.Fatalf("entries: %+v %v", entries, err)
	}
	if err := recorder.Flush(db.Ctx); err != nil {
		t.Fatal(err)
	}
	entries, err = recorder.List(db.Ctx, Filter{Level: "error", Search: "SHOP"})
	if err != nil || len(entries) != 1 || entries[0].Count != 4 || fmt.Sprint(entries[0].Details["document_id"]) != "77" {
		t.Fatalf("grouped: %+v %v", entries, err)
	}
	if entries[0].Source == "" || entries[0].Source[0] == '/' {
		t.Errorf("source %q", entries[0].Source)
	}
	seen := map[int64]bool{}
	filter := Filter{Limit: 1}
	for range 3 {
		page, err := recorder.List(db.Ctx, filter)
		if err != nil || len(page) != 1 || seen[page[0].ID] {
			t.Fatalf("page: %+v %v", page, err)
		}
		seen[page[0].ID] = true
		filter.BeforeTime, filter.BeforeID = page[0].LastSeen, page[0].ID
	}
	if err := recorder.prune(db.Ctx, time.Now().Add(-time.Hour), 2); err != nil {
		t.Fatal(err)
	}
	if entries, _ = recorder.List(db.Ctx, Filter{}); len(entries) != 2 {
		t.Fatalf("row limit: %d", len(entries))
	}
	if err := recorder.prune(db.Ctx, time.Now().Add(time.Hour), 10); err != nil {
		t.Fatal(err)
	}
	if entries, _ = recorder.List(db.Ctx, Filter{}); len(entries) != 0 {
		t.Fatalf("retention: %d", len(entries))
	}
}

func TestRecorderIsBounded(t *testing.T) {
	recorder := New()
	logger := slog.New(recorder.Handler())
	for i := range 2 * maxPending {
		logger.Error("failed", "operation", fmt.Sprint(i))
	}
	if len(recorder.pending) != maxPending {
		t.Fatalf("pending = %d", len(recorder.pending))
	}
}
