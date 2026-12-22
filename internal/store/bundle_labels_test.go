package store_test

import (
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
	"testing"
)

func TestBundleLabelsUseStudioCatalog(t *testing.T) {
	db := dbtest.New(t)
	repo := store.NewSettings(db.Queries())
	settings := service.NewSettingsService(repo)
	ctx := t.Context()
	rows := []store.Translation{
		{Domain: "studio", Key: "bundle.first.Title", Language: "fr", Text: "Titre"},
		{Domain: "studio", Key: "bundle.second.Title", Language: "fr", Text: "Nom"},
	}
	if _, err := settings.InstallCatalog(ctx, rows, false); err != nil {
		t.Fatal(err)
	}
	changed := rows[0]
	changed.Text = "Edited"
	if err := repo.UpsertTranslation(ctx, changed); err != nil {
		t.Fatal(err)
	}
	if _, err := settings.InstallCatalog(ctx, rows, false); err != nil {
		t.Fatal(err)
	}
	list, err := settings.TranslationsByLanguage(ctx, "fr")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []store.Translation{changed, rows[1]} {
		found := false
		for _, v := range list {
			if v.Domain == want.Domain && v.Key == want.Key && v.Text == want.Text {
				found = true
			}
		}
		if !found {
			t.Fatal(want)
		}
	}
}
