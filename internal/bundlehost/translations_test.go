package bundlehost

import (
	"errors"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestRegisterTranslations(t *testing.T) {
	db := dbtest.New(t)
	settings := service.NewSettingsService(store.NewSettings(db.Queries()))
	host := &Host{key: "forms", settings: settings, languages: service.NewLanguageService(store.NewLanguages(db.Queries()))}
	user := bundleaccess.FromUser(core.UserAccess{UserID: 1})
	if err := host.RegisterTranslations(db.Ctx, bundle.Access{}, []string{"Firma"}); !errors.Is(err, bundle.ErrNoAccess) {
		t.Fatalf("without a user = %v", err)
	}
	if err := host.RegisterTranslations(db.Ctx, user, []string{"Firma", " Firma ", "", "form.name"}); err != nil {
		t.Fatal(err)
	}
	read := func() map[string]string {
		rows, err := settings.Translations(db.Ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, row := range rows {
			if row.Domain == "forms" {
				out[row.Key] = row.Text
			}
		}
		return out
	}
	rows := read()
	if len(rows) != 2 || rows["Firma"] != "Firma" || rows["form.name"] != "form.name" {
		t.Fatalf("rows = %v", rows)
	}
	if _, err := db.Pool.Exec(db.Ctx, `UPDATE translations SET text='Name' WHERE domain='forms' AND key='form.name'`); err != nil {
		t.Fatal(err)
	}
	if err := host.RegisterTranslations(db.Ctx, user, []string{"form.name"}); err != nil {
		t.Fatal(err)
	}
	if got := read()["form.name"]; got != "Name" {
		t.Fatalf("saved translation = %q", got)
	}
	host.key = "messages"
	if err := host.RegisterTranslations(db.Ctx, user, []string{"x"}); err == nil {
		t.Fatal("the bundle writes to a foreign domain")
	}
}
