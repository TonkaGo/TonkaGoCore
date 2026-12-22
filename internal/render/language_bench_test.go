package render

import (
	"strconv"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func BenchmarkLanguageCatalog(b *testing.B) {
	rows := make([]core.Translation, 12000)
	for i := range rows {
		domain := "studio"
		if i < 200 {
			domain = "messages"
		}
		rows[i] = core.Translation{Key: strconv.Itoa(i), Domain: domain, Text: "Hello"}
	}
	b.ReportAllocs()
	for b.Loop() {
		support := BuildLanguageSupport(nil, func(string) ([]core.Translation, error) { return rows, nil }, func(string) string { return "" }, "en")
		if support.Lookup("messages", "10") != "Hello" {
			b.Fatal("missing text")
		}
	}
}
