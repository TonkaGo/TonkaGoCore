package service

// Translation export/import (ReferenceCMS style): CSV with all languages as
// columns (Studio dialect: delimiter ';', RFC 4180 quoting, UTF-8 with
// BOM) and XLIFF 1.2 per language (the interchange format of the
// classic translation tools). Both formats round-trip through the same
// upsert path, so validation and rights stay in one place.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"github.com/tonkago/tonkago/internal/core"
)

// ExportCSV renders every translation as CSV (header: key,<lang>...).
func (s *SettingsService) ExportCSV(ctx context.Context) ([]byte, error) {
	rows, err := s.store.Translations(ctx)
	if err != nil {
		return nil, err
	}
	grouped := groupTranslations(rows)
	keys := sortedKeys(grouped)
	languages := unionLanguages(rows)

	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF") // UTF-8 BOM for Excel
	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'
	header := append([]string{"key"}, languages...)
	if err := writer.Write(header); err != nil {
		return nil, fmt.Errorf("csv header: %w", err)
	}
	for _, key := range keys {
		row := make([]string, 0, len(header))
		row = append(row, key)
		for _, language := range languages {
			row = append(row, grouped[key][language])
		}
		if err := writer.Write(row); err != nil {
			return nil, fmt.Errorf("csv row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("csv write: %w", err)
	}
	return buffer.Bytes(), nil
}

// ExportXLIFF renders the translations of one language as XLIFF 1.2
// (source = key, target = text).
func (s *SettingsService) ExportXLIFF(ctx context.Context, language string) ([]byte, error) {
	rows, err := s.store.TranslationsByLanguage(ctx, language)
	if err != nil {
		return nil, err
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].Key < rows[b].Key })
	document := xliffDocument{
		XMLName: xml.Name{Local: "xliff"},
		Version: "1.2",
		Xmlns:   "urn:oasis:names:tc:xliff:document:1.2",
		File: xliffFile{
			Original:       "tonkago",
			Datatype:       "plaintext",
			SourceLanguage: "key",
			TargetLanguage: language,
			Body:           xliffBody{Units: make([]xliffUnit, 0, len(rows))},
		},
	}
	for index, row := range rows {
		document.File.Body.Units = append(document.File.Body.Units, xliffUnit{
			ID:      index + 1,
			Resname: row.Key,
			Source:  row.Key,
			Target:  row.Text,
		})
	}
	var buffer bytes.Buffer
	buffer.WriteString(xml.Header)
	encoder := xml.NewEncoder(&buffer)
	encoder.Indent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return nil, fmt.Errorf("xliff encode: %w", err)
	}
	return buffer.Bytes(), nil
}

// ImportTranslations validates and upserts parsed rows; it returns the
// counts (imported/skipped) — skipped rows carry invalid keys,
// languages or empty texts and never abort the import.
func (s *SettingsService) ImportTranslations(ctx context.Context, access core.UserAccess, rows []core.Translation) (imported int, skipped int, err error) {
	for _, row := range rows {
		if err := s.UpsertTranslation(ctx, access, row); err != nil {
			skipped++
			continue
		}
		imported++
	}
	return imported, skipped, nil
}

// ParseTranslationCSV parses exported CSV (BOM optional; the first
// column is the key, every further column a language).
func ParseTranslationCSV(data []byte) ([]core.Translation, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("csv parse: %w", err)
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("csv: leer")
	}
	header := records[0]
	languages := make([]string, 0, len(header)-1)
	for _, column := range header[1:] {
		languages = append(languages, strings.TrimSpace(column))
	}
	rows := []core.Translation{}
	for _, record := range records[1:] {
		if len(record) == 0 || strings.TrimSpace(record[0]) == "" {
			continue
		}
		for index, language := range languages {
			text := ""
			if index+1 < len(record) {
				text = strings.TrimSpace(record[index+1])
			}
			if language == "" || text == "" {
				continue
			}
			rows = append(rows, core.Translation{Key: strings.TrimSpace(record[0]), Language: language, Text: text})
		}
	}
	return rows, nil
}

// ParseTranslationXLIFF parses an XLIFF 1.2 document (resname or
// source = key, target = text).
func ParseTranslationXLIFF(data []byte) ([]core.Translation, error) {
	var document xliffDocument
	if err := xml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("xliff parse: %w", err)
	}
	rows := []core.Translation{}
	for _, unit := range document.File.Body.Units {
		key := unit.Resname
		if key == "" {
			key = strings.TrimSpace(unit.Source)
		}
		text := strings.TrimSpace(unit.Target)
		if key == "" || text == "" {
			continue
		}
		rows = append(rows, core.Translation{Key: key, Language: document.File.TargetLanguage, Text: text})
	}
	return rows, nil
}

// DetectTranslationFormat reports "csv" or "xliff" by content sniffing.
func DetectTranslationFormat(data []byte) string {
	trimmed := bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if bytes.Contains(bytes.TrimSpace(trimmed), []byte("<xliff")) {
		return "xliff"
	}
	return "csv"
}

// groupTranslations builds key → language → text.
func groupTranslations(rows []core.Translation) map[string]map[string]string {
	grouped := map[string]map[string]string{}
	for _, row := range rows {
		if grouped[row.Key] == nil {
			grouped[row.Key] = map[string]string{}
		}
		grouped[row.Key][row.Language] = row.Text
	}
	return grouped
}

func sortedKeys(grouped map[string]map[string]string) []string {
	keys := make([]string, 0, len(grouped))
	for key := range grouped {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// unionLanguages collects the distinct languages of the rows (sorted).
func unionLanguages(rows []core.Translation) []string {
	seen := map[string]struct{}{}
	languages := []string{}
	for _, row := range rows {
		if _, ok := seen[row.Language]; !ok {
			seen[row.Language] = struct{}{}
			languages = append(languages, row.Language)
		}
	}
	sort.Strings(languages)
	return languages
}

// --- XLIFF 1.2 structures (subset) ---

type xliffDocument struct {
	XMLName xml.Name  `xml:"xliff"`
	Version string    `xml:"version,attr"`
	Xmlns   string    `xml:"xmlns,attr"`
	File    xliffFile `xml:"file"`
}

type xliffFile struct {
	Original       string    `xml:"original,attr"`
	Datatype       string    `xml:"datatype,attr"`
	SourceLanguage string    `xml:"source-language,attr"`
	TargetLanguage string    `xml:"target-language,attr"`
	Body           xliffBody `xml:"body"`
}

type xliffBody struct {
	Units []xliffUnit `xml:"trans-unit"`
}

type xliffUnit struct {
	ID      int    `xml:"id,attr"`
	Resname string `xml:"resname,attr"`
	Source  string `xml:"source"`
	Target  string `xml:"target"`
}
