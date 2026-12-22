package service

// Translation export/import (editor-style): CSV with all languages as
// columns (Studio dialect: delimiter ';', RFC 4180 quoting, UTF-8 with
// BOM) and XLIFF 1.2 per language (the interchange format of the
// classic translation tools). Both formats round-trip through the same
// upsert path, so validation and rights stay in one place.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// ExportCSV renders one domain as CSV (header: domain,key,<lang>...).
func (s *SettingsService) ExportCSV(ctx context.Context, domains ...string) ([]byte, error) {
	rows, err := s.store.Translations(ctx)
	if err != nil {
		return nil, err
	}
	rows = translationsInDomain(rows, domains)
	grouped := groupTranslations(rows)
	keys := sortedKeys(grouped)
	languages := unionLanguages(rows)

	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF") // UTF-8 BOM for Excel
	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'
	domain := "messages"
	if len(domains) > 0 {
		domain = translationDomain(domains[0])
	}
	header := append([]string{"domain", "key"}, languages...)
	if err := writer.Write(header); err != nil {
		return nil, fmt.Errorf("csv header: %w", err)
	}
	for _, key := range keys {
		row := make([]string, 0, len(header))
		row = append(row, core.CSVText(domain), core.CSVText(key))
		for _, language := range languages {
			row = append(row, core.CSVText(grouped[key][language]))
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
func (s *SettingsService) ExportXLIFF(ctx context.Context, language string, domains ...string) ([]byte, error) {
	rows, err := s.store.TranslationsByLanguage(ctx, language)
	if err != nil {
		return nil, err
	}
	rows = translationsInDomain(rows, domains)
	domain := "messages"
	if len(domains) > 0 {
		domain = translationDomain(domains[0])
	}
	sort.Slice(rows, func(a, b int) bool { return rows[a].Key < rows[b].Key })
	document := xliffDocument{
		XMLName: xml.Name{Local: "xliff"},
		Version: "1.2",
		Xmlns:   "urn:oasis:names:tc:xliff:document:1.2",
		File: xliffFile{
			Original:       "tonkago:" + domain,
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

func translationsInDomain(rows []core.Translation, domains []string) []core.Translation {
	domain := "messages"
	if len(domains) > 0 {
		domain = translationDomain(domains[0])
	}
	filtered := make([]core.Translation, 0, len(rows))
	for _, row := range rows {
		if translationDomain(row.Domain) == domain {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// ImportTranslations validates and upserts parsed rows; it returns the
// counts (imported/skipped) — skipped rows carry invalid keys,
// languages or empty texts and never abort the import.
func (s *SettingsService) ImportTranslations(ctx context.Context, access core.UserAccess, rows []core.Translation) (imported int, skipped int, err error) {
	if !access.HasPermission(PermissionSettingsManage) {
		return 0, 0, core.ErrForbidden
	}
	for _, row := range rows {
		if err := s.UpsertTranslation(ctx, access, row); err != nil {
			var validation *ValidationError
			if errors.As(err, &validation) || errors.Is(err, core.ErrInvalid) {
				skipped++
				continue
			}
			return imported, skipped, fmt.Errorf("import translation: %w", err)
		}
		imported++
	}
	return imported, skipped, nil
}

// ParseTranslationCSV accepts domain-aware and older key-only exports.
func ParseTranslationCSV(data []byte) ([]core.Translation, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("csv parse: %w", err)
	}
	if len(records) < 1 {
		return nil, fmt.Errorf("csv: empty")
	}
	header := records[0]
	keyIndex := 0
	if len(header) > 1 && header[0] == "domain" && header[1] == "key" {
		keyIndex = 1
	}
	languages := make([]string, 0, len(header)-keyIndex-1)
	for _, column := range header[keyIndex+1:] {
		languages = append(languages, strings.TrimSpace(column))
	}
	rows := []core.Translation{}
	for _, record := range records[1:] {
		if len(record) <= keyIndex || strings.TrimSpace(record[keyIndex]) == "" {
			continue
		}
		domain := ""
		if keyIndex == 1 {
			domain = core.CSVValue(strings.TrimSpace(record[0]))
			if domain == "" {
				return nil, fmt.Errorf("csv: translation section is missing")
			}
		}
		for index, language := range languages {
			text := ""
			if index+keyIndex+1 < len(record) {
				text = core.CSVValue(strings.TrimSpace(record[index+keyIndex+1]))
			}
			if language == "" || text == "" {
				continue
			}
			rows = append(rows, core.Translation{Domain: domain, Key: core.CSVValue(strings.TrimSpace(record[keyIndex])), Language: language, Text: text})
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
	domain := strings.TrimPrefix(document.File.Original, "tonkago:")
	if domain == document.File.Original {
		domain = ""
	}
	for _, unit := range document.File.Body.Units {
		key := unit.Resname
		if key == "" {
			key = strings.TrimSpace(unit.Source)
		}
		text := strings.TrimSpace(unit.Target)
		if key == "" || text == "" {
			continue
		}
		rows = append(rows, core.Translation{Domain: domain, Key: key, Language: document.File.TargetLanguage, Text: text})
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

// ParseTranslationCSVLax parses a catalog CSV and skips malformed rows
// instead of failing the whole file (shipped catalogs must never take
// the server down); it returns the usable rows and the skipped count.
func ParseTranslationCSVLax(data []byte) ([]core.Translation, int, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	records := make([][]string, 0, 256)
	var record []string
	var cell strings.Builder
	quoted := false
	flushCell := func() {
		record = append(record, cell.String())
		cell.Reset()
	}
	for scanner.Scan() {
		line := scanner.Text()
		i := 0
		for i < len(line) {
			c := line[i]
			if quoted {
				if c == '"' {
					if i+1 < len(line) && line[i+1] == '"' {
						cell.WriteByte('"')
						i += 2
						continue
					}
					quoted = false
					i++
					continue
				}
				cell.WriteByte(c)
				i++
				continue
			}
			switch c {
			case '"':
				quoted = true
			case ';':
				flushCell()
			default:
				cell.WriteByte(c)
			}
			i++
		}
		// Unfinished quoted cell: the literal continues on the next line.
		if quoted {
			cell.WriteByte('\n')
			continue
		}
		flushCell()
		records = append(records, record)
		record = nil
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, fmt.Errorf("csv scan: %w", err)
	}
	if quoted || len(record) > 0 {
		flushCell()
		records = append(records, record)
	}
	if len(records) == 0 {
		return nil, 0, fmt.Errorf("csv: empty")
	}
	header := records[0]
	keyIndex := 0
	if len(header) > 1 && header[0] == "domain" && header[1] == "key" {
		keyIndex = 1
	}
	languages := header[keyIndex+1:]
	rows := []core.Translation{}
	skipped := 0
	for _, rec := range records[1:] {
		if len(rec) <= keyIndex || strings.TrimSpace(rec[keyIndex]) == "" {
			skipped++
			continue
		}
		domain := ""
		if keyIndex == 1 {
			domain = strings.TrimSpace(rec[0])
			if domain == "" {
				skipped++
				continue
			}
		}
		rowUsed := false
		for index, language := range languages {
			text := ""
			if index+keyIndex+1 < len(rec) {
				text = strings.TrimSpace(rec[index+keyIndex+1])
			}
			if language == "" || text == "" {
				continue
			}
			rows = append(rows, core.Translation{Domain: domain, Key: strings.TrimSpace(rec[keyIndex]), Language: language, Text: text})
			rowUsed = true
		}
		if !rowUsed {
			skipped++
		}
	}
	return rows, skipped, nil
}
