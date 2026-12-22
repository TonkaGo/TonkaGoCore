package store_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/versioning"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func sampleVersion(elementType core.ElementType, elementID, number int64, kind string) versioning.Version {
	snapshot, _ := json.Marshal(map[string]any{"n": number})
	return versioning.Version{
		ElementType:   elementType,
		ElementID:     elementID,
		Number:        int(number),
		Kind:          kind,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   "abc",
		Snapshot:      snapshot,
		CreatedAt:     time.Now().UTC(),
	}
}

func createVersionTestUser(t *testing.T, db *dbtest.DB, username string) int64 {
	t.Helper()
	created, err := store.NewUsers(db.Queries()).Create(db.Ctx, core.NewUser{
		Username:     username,
		Email:        username + "@example.com",
		PasswordHash: "hash",
		DisplayName:  username,
	})
	if err != nil {
		t.Fatalf("create user %s: %v", username, err)
	}
	return created.ID
}

func TestVersionRoundtrip(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewVersions(db.Queries())
	userID := createVersionTestUser(t, db, "version-user")
	restoredFrom := 2
	note := "Wiederhergestellt"
	created, err := repo.Insert(db.Ctx, versioning.Version{
		ElementType:   core.ElementObject,
		ElementID:     11,
		Number:        3,
		Kind:          versioning.KindSave,
		UserID:        &userID,
		Note:          &note,
		RestoredFrom:  &restoredFrom,
		SchemaVersion: versioning.SchemaVersion,
		ContentHash:   "hash-3",
		Snapshot:      []byte(`{"title":"Hallo"}`),
		Pinned:        true,
		CreatedAt:     time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if created.ID == 0 || created.Pinned != true || created.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", created)
	}

	found, err := repo.Get(db.Ctx, core.ElementObject, 11, 3)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if found == nil {
		t.Fatal("version must exist")
	}
	if found.UserID == nil || *found.UserID != userID || found.Note == nil || *found.Note != note ||
		found.RestoredFrom == nil || *found.RestoredFrom != 2 {
		t.Fatalf("optional fields lost: %+v", found)
	}
	var snapshotValue map[string]any
	if err := json.Unmarshal(found.Snapshot, &snapshotValue); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snapshotValue["title"] != "Hallo" {
		t.Fatalf("snapshot = %s", found.Snapshot)
	}

	missing, err := repo.Get(db.Ctx, core.ElementObject, 11, 99)
	if err != nil {
		t.Fatalf("get missing: %v", err)
	}
	if missing != nil {
		t.Fatal("unknown version must return nil")
	}
}

func TestSystemVersionCannotClaimUser(t *testing.T) {
	db := dbtest.New(t)
	userID := createVersionTestUser(t, db, "system-actor-test")
	actor := "system"
	version := sampleVersion(core.ElementObject, 11, 1, versioning.KindSave)
	version.UserID = &userID
	version.ActorKind = &actor
	if _, err := store.NewVersions(db.Queries()).Insert(db.Ctx, version); err == nil {
		t.Fatal("system version with a user was accepted")
	}
}

func TestListVersionsIsNewestFirst(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewVersions(db.Queries())

	for _, number := range []int64{1, 2, 3} {
		if _, err := repo.Insert(db.Ctx, sampleVersion(core.ElementObject, 5, number, versioning.KindSave)); err != nil {
			t.Fatalf("insert %d: %v", number, err)
		}
	}

	versions, err := repo.List(db.Ctx, core.ElementObject, 5)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(versions) != 3 {
		t.Fatalf("versions = %d, want 3", len(versions))
	}
	if versions[0].Number != 3 || versions[2].Number != 1 {
		t.Fatalf("order = %d, %d, %d", versions[0].Number, versions[1].Number, versions[2].Number)
	}

	other, err := repo.List(db.Ctx, core.ElementObject, 6)
	if err != nil {
		t.Fatalf("list other: %v", err)
	}
	if len(other) != 0 {
		t.Fatalf("other element versions = %d, want 0", len(other))
	}
}

func TestDeleteSpecificAndAllVersions(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewVersions(db.Queries())

	for _, number := range []int64{1, 2, 3} {
		if _, err := repo.Insert(db.Ctx, sampleVersion(core.ElementObject, 5, number, versioning.KindSave)); err != nil {
			t.Fatalf("insert %d: %v", number, err)
		}
	}

	affected, err := repo.Delete(db.Ctx, core.ElementObject, 5, []int{1, 3})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if affected != 2 {
		t.Fatalf("deleted = %d, want 2", affected)
	}
	if affected, err := repo.Delete(db.Ctx, core.ElementObject, 5, nil); err != nil || affected != 0 {
		t.Fatalf("delete nothing = %d, %v", affected, err)
	}

	affected, err = repo.DeleteAll(db.Ctx, core.ElementObject, 5)
	if err != nil || affected != 1 {
		t.Fatalf("delete all = %d, %v", affected, err)
	}
}

func TestDraftUpsertGetAndDelete(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewVersions(db.Queries())
	userID := createVersionTestUser(t, db, "draft-user")

	base := 4
	if err := repo.UpsertDraft(db.Ctx, versioning.Draft{
		ElementType: core.ElementObject,
		ElementID:   9,
		UserID:      userID,
		BaseVersion: &base,
		Snapshot:    []byte(`{"v":1}`),
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	draft, err := repo.GetDraft(db.Ctx, core.ElementObject, 9, userID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if draft == nil || draft.BaseVersion == nil || *draft.BaseVersion != 4 {
		t.Fatalf("draft = %+v", draft)
	}

	// Upsert again replaces the draft instead of duplicating it.
	newer := 5
	if err := repo.UpsertDraft(db.Ctx, versioning.Draft{
		ElementType: core.ElementObject,
		ElementID:   9,
		UserID:      userID,
		BaseVersion: &newer,
		Snapshot:    []byte(`{"v":2}`),
	}); err != nil {
		t.Fatalf("upsert again: %v", err)
	}
	draft, err = repo.GetDraft(db.Ctx, core.ElementObject, 9, userID)
	if err != nil {
		t.Fatalf("get again: %v", err)
	}
	if draft == nil || *draft.BaseVersion != 5 {
		t.Fatalf("draft after upsert = %+v", draft)
	}
	var draftValue map[string]any
	if err := json.Unmarshal(draft.Snapshot, &draftValue); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if draftValue["v"] != float64(2) {
		t.Fatalf("snapshot value = %v", draftValue["v"])
	}

	existed, err := repo.DeleteDraft(db.Ctx, core.ElementObject, 9, userID)
	if err != nil || !existed {
		t.Fatalf("delete draft = %v, %v", existed, err)
	}
	existed, err = repo.DeleteDraft(db.Ctx, core.ElementObject, 9, userID)
	if err != nil || existed {
		t.Fatalf("second delete = %v, %v", existed, err)
	}
	if _, err := repo.GetDraft(db.Ctx, core.ElementObject, 9, userID); err != nil {
		t.Fatalf("get after delete: %v", err)
	}
}

func TestDeleteDraftBeforeKeepsNewerDrafts(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewVersions(db.Queries())
	userID := createVersionTestUser(t, db, "draft-guard")
	if err := repo.UpsertDraft(db.Ctx, versioning.Draft{
		ElementType: core.ElementDocument,
		ElementID:   3,
		UserID:      userID,
		Snapshot:    []byte(`{}`),
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	// A cutoff before the draft write keeps it (concurrent newer draft).
	existed, err := repo.DeleteDraftBefore(db.Ctx, core.ElementDocument, 3, userID, time.Now().Add(-time.Hour))
	if err != nil || existed {
		t.Fatalf("old cutoff kept the draft: existed=%v, %v", existed, err)
	}
	// A cutoff after the draft write removes it.
	existed, err = repo.DeleteDraftBefore(db.Ctx, core.ElementDocument, 3, userID, time.Now().Add(time.Hour))
	if err != nil || !existed {
		t.Fatalf("future cutoff deleted the draft: existed=%v, %v", existed, err)
	}
}

func TestDeleteDraftsForElement(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewVersions(db.Queries())
	first := createVersionTestUser(t, db, "draft-first")
	second := createVersionTestUser(t, db, "draft-second")

	for _, user := range []int64{first, second} {
		if err := repo.UpsertDraft(db.Ctx, versioning.Draft{
			ElementType: core.ElementObject,
			ElementID:   9,
			UserID:      user,
			Snapshot:    []byte(`{}`),
		}); err != nil {
			t.Fatalf("upsert: %v", err)
		}
	}

	affected, err := repo.DeleteDraftsForElement(db.Ctx, core.ElementObject, 9)
	if err != nil || affected != 2 {
		t.Fatalf("delete drafts = %d, %v", affected, err)
	}
}
