package tonkago

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestWithTranslations(t *testing.T) {
	options := &runOptions{}
	WithTranslations([]byte("domain;key;en;de\nmessages;Menu;Menu;Menü\n"))(options)
	WithTranslations([]byte("key;de\nFeatures;Funktionen\n"))(options)
	want := []core.Translation{
		{Domain: "messages", Key: "Menu", Language: "en", Text: "Menu"},
		{Domain: "messages", Key: "Menu", Language: "de", Text: "Menü"},
		{Domain: "messages", Key: "Features", Language: "de", Text: "Funktionen"},
	}
	if len(options.errs) != 0 || len(options.translations) != len(want) {
		t.Fatalf("rows = %+v, errors = %v", options.translations, options.errs)
	}
	for i := range want {
		if options.translations[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, options.translations[i], want[i])
		}
	}
	WithTranslations(nil)(options)
	if len(options.errs) != 1 {
		t.Fatalf("an empty file must be reported: %v", options.errs)
	}
}
