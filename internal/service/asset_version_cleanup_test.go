package service_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/storage"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// The cleanup follows the settings, keeps the uploads and frees only content
// that nothing needs any more.
func TestCleanupVersionsOfAssets(t *testing.T) {
	db := dbtest.New(t)
	ctx := t.Context()
	root := t.TempDir()
	local, err := storage.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	rows := store.NewAssets(db.Pool, db.Queries())
	assets := service.NewAssetService(rows, rows, local)

	keys := map[string]string{}
	// Endings come from the file name and may hold any character.
	const ending = `.jpg "copy" ä-1`
	save := func(content string) string {
		t.Helper()
		checksum, _, err := local.Save(ctx, strings.NewReader(content), ending)
		if err != nil {
			t.Fatal(err)
		}
		keys[content] = storage.Key(checksum, ending)
		old := time.Now().AddDate(0, 0, -60)
		if err := os.Chtimes(filepath.Join(root, keys[content]), old, old); err != nil {
			t.Fatal(err)
		}
		return keys[content]
	}
	insert := func(path, current string) (id int64) {
		t.Helper()
		if err := db.Pool.QueryRow(ctx, `INSERT INTO assets (filename, path, type, mime_type, size_bytes, checksum, storage_key) VALUES ($1, $2, 'image', 'image/jpeg', 1, 'x', $3) RETURNING id`, strings.Trim(path, "/"), path, current).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	version := func(id int64, number int, kind, key string, days int) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, `INSERT INTO asset_versions (asset_id, version, kind, storage_key, checksum, size_bytes, created_at) VALUES ($1, $2, $3, $4, 'x', 1, now() - make_interval(days => $5))`, id, number, kind, key, days); err != nil {
			t.Fatal(err)
		}
	}

	photo := insert("/photo.jpg", save("edit 7"))
	version(photo, 1, "upload", save("original"), 60)
	version(photo, 2, "edit", save("edit 2"), 59)
	version(photo, 3, "edit", save("shared"), 58)
	version(photo, 4, "edit", save("trashed"), 57)
	version(photo, 5, "replace", save("new upload"), 56)
	version(photo, 6, "edit", save("recent"), 1)
	version(photo, 7, "edit", keys["edit 7"], 0)
	other := insert("/other.jpg", keys["shared"])
	version(other, 1, "upload", keys["shared"], 60)
	payload, _ := json.Marshal(map[string]any{"asset": map[string]string{"StorageKey": keys["trashed"]}})
	if _, err := db.Pool.Exec(ctx, `INSERT INTO recycle_bin (element_kind, element_id, path, key_name, element_type, payload) VALUES ('asset', 999, '/gone.jpg', 'gone.jpg', 'image', $1)`, payload); err != nil {
		t.Fatal(err)
	}

	numbers := func() (out []int) {
		t.Helper()
		history, err := rows.ListAssetVersions(ctx, photo)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range history {
			out = append(out, row.Version)
		}
		return out
	}
	stored := func(content string, want bool) {
		t.Helper()
		if got, err := local.Exists(ctx, keys[content]); err != nil || got != want {
			t.Errorf("content %q stored = %v, %v, want %v", content, got, err, want)
		}
	}

	// Version 7 stays by number, version 6 by age, 5 and 1 as uploads.
	retention := service.VersionRetention{KeepStepsAssets: 1, KeepDaysAssets: 30}
	report, err := assets.CleanupVersions(ctx, retention, time.Now(), true)
	if err != nil || len(report.Deleted) != 3 || report.VersionsDeleted != 0 || len(numbers()) != 7 {
		t.Fatalf("dry run = %+v, %v, versions %v", report, err, numbers())
	}
	stored("edit 2", true)
	report, err = assets.CleanupVersions(ctx, retention, time.Now(), false)
	if err != nil || report.VersionsDeleted != 3 {
		t.Fatalf("cleanup = %+v, %v", report, err)
	}
	if got := numbers(); !slices.Equal(got, []int{7, 6, 5, 1}) {
		t.Errorf("versions = %v, want 7, 6 and the uploads 5 and 1", got)
	}
	stored("edit 2", false)
	for _, content := range []string{"original", "new upload", "shared", "trashed", "recent", "edit 7"} {
		stored(content, true)
	}

	// Deleting by hand frees the content too.
	if err := assets.DeleteVersion(ctx, adminAccess(), 1, photo, 1, false); err == nil {
		t.Error("the original was deleted without a confirmation")
	}
	stored("original", true)
	if err := assets.DeleteVersion(ctx, adminAccess(), 1, photo, 1, true); err != nil {
		t.Fatal(err)
	}
	stored("original", false)
}

func TestRemoveUnusedKeepsFreshContent(t *testing.T) {
	root := t.TempDir()
	local, err := storage.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	checksum, _, err := local.Save(t.Context(), bytes.NewReader([]byte("x")), ".txt")
	if err != nil {
		t.Fatal(err)
	}
	key := storage.Key(checksum, ".txt")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(filepath.Join(root, key), old, old); err != nil {
		t.Fatal(err)
	}
	// The same upload again: the content is about to be used.
	if _, _, err := local.Save(t.Context(), bytes.NewReader([]byte("x")), ".txt"); err != nil {
		t.Fatal(err)
	}
	if freed, err := local.RemoveUnused(t.Context(), key); err != nil || freed != 0 {
		t.Errorf("fresh content = %d, %v", freed, err)
	}
	if err := os.Chtimes(filepath.Join(root, key), old, old); err != nil {
		t.Fatal(err)
	}
	if freed, err := local.RemoveUnused(t.Context(), key); err != nil || freed != 1 {
		t.Errorf("old content = %d, %v", freed, err)
	}
	if entries, _ := filepath.Glob(filepath.Join(root, "unused-*")); len(entries) != 0 {
		t.Errorf("left over: %v", entries)
	}
}
