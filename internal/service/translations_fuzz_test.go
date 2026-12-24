package service

import "testing"

func FuzzParseTranslationCSV(f *testing.F) {
	f.Add([]byte("domain;key;de;en\nadmin;save;Speichern;Save\n"))
	f.Add([]byte("key;de\nsave;Speichern\n"))
	f.Add([]byte("\xEF\xBB\xBFdomain;key\n;x\n"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		rows, err := ParseTranslationCSV(raw)
		if err != nil {
			rows = nil
		}
		lax, _, err := ParseTranslationCSVLax(raw)
		if err == nil {
			rows = append(rows, lax...)
		}
		for _, row := range rows {
			if row.Language == "" || row.Text == "" {
				t.Fatalf("incomplete row %+v", row)
			}
		}
	})
}
