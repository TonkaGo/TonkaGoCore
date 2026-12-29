package form

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // DecodeConfig for uploaded GIFs
	_ "image/jpeg" // DecodeConfig for uploaded JPEGs
	_ "image/png"  // DecodeConfig for uploaded PNGs
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	_ "golang.org/x/image/webp" // DecodeConfig for uploaded WebP images
)

const (
	// DefaultMaxFileSize applies without MaxSize (5 MiB).
	DefaultMaxFileSize int64 = 5 << 20
	// MaxFileSizeLimit is the hard cap per file (25 MiB).
	MaxFileSizeLimit int64 = 25 << 20
	maxImagePixels         = 50_000_000
)

// fileType is one accepted upload type: the content must match.
type fileType struct {
	mime    string
	check   func(head []byte) bool
	archive bool
	// text marks a type whose content check must run on the whole file,
	// not just the sniffed head (utf8/NUL validation of txt and csv).
	text bool
}

func sniffed(prefix string) func([]byte) bool {
	return func(head []byte) bool { return strings.HasPrefix(http.DetectContentType(head), prefix) }
}

func zipContainer(head []byte) bool { return bytes.HasPrefix(head, []byte("PK\x03\x04")) }

func plainText(head []byte) bool {
	return utf8.Valid(head) && !bytes.ContainsRune(head, 0) && strings.HasPrefix(http.DetectContentType(head), "text/plain")
}

// uploadTypes are the extensions a form may accept. Active content
// (svg, html, js, office macros) is deliberately not available.
var uploadTypes = map[string]fileType{
	"pdf":  {mime: "application/pdf", check: func(head []byte) bool { return bytes.HasPrefix(head, []byte("%PDF-")) }},
	"jpg":  {mime: "image/jpeg", check: sniffed("image/jpeg")},
	"jpeg": {mime: "image/jpeg", check: sniffed("image/jpeg")},
	"png":  {mime: "image/png", check: sniffed("image/png")},
	"gif":  {mime: "image/gif", check: sniffed("image/gif")},
	"webp": {mime: "image/webp", check: sniffed("image/webp")},
	"txt":  {mime: "text/plain", check: plainText, text: true},
	"csv":  {mime: "text/csv", check: plainText, text: true},
	"docx": {mime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", check: zipContainer, archive: true},
	"xlsx": {mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", check: zipContainer, archive: true},
	"pptx": {mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation", check: zipContainer, archive: true},
	"odt":  {mime: "application/vnd.oasis.opendocument.text", check: zipContainer, archive: true},
	"ods":  {mime: "application/vnd.oasis.opendocument.spreadsheet", check: zipContainer, archive: true},
	"zip":  {mime: "application/zip", check: zipContainer, archive: true},
}

var defaultAccept = []string{"pdf", "jpg", "jpeg", "png", "webp"}

// File is one validated upload.
type File struct {
	// Filename is sanitized (no path, safe characters, checked
	// extension).
	Filename    string
	ContentType string
	Size        int64
	Data        []byte
	// AssetID and AssetPath are set when the field stores uploads as
	// assets (ToAsset).
	AssetID   int64
	AssetPath string
}

// Accept limits the file field to these extensions (pdf, jpg, jpeg,
// png, gif, webp, txt, csv, docx, xlsx, pptx, odt, ods, zip). Default:
// pdf, jpg, jpeg, png, webp. The content must match the extension.
func Accept(extensions ...string) FieldOption {
	cleaned := make([]string, 0, len(extensions))
	for _, extension := range extensions {
		extension = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
		if _, ok := uploadTypes[extension]; !ok {
			panic(fmt.Sprintf("form.Accept: file type %q is not supported", extension))
		}
		cleaned = append(cleaned, extension)
	}
	return func(f *Field) { f.Accept = cleaned }
}

// MaxSize limits one file in bytes (default 5 MiB, at most 25 MiB).
func MaxSize(bytes int64) FieldOption {
	if bytes < 1 || bytes > MaxFileSizeLimit {
		panic(fmt.Sprintf("form.MaxSize: %d bytes is outside 1 … %d", bytes, MaxFileSizeLimit))
	}
	return func(f *Field) { f.MaxSize = bytes }
}

// MaxFiles allows several files in one field (default 1).
func MaxFiles(n int) FieldOption {
	if n < 1 || n > 20 {
		panic("form.MaxFiles: 1 … 20 files")
	}
	return func(f *Field) { f.MaxFiles = n }
}

// ToAsset stores the uploads as assets in this folder (placeholders
// {year}, {month}, {day}, {form}). Assets stay private: they are only
// delivered publicly once a published page uses them.
func ToAsset(folder string) FieldOption {
	if !strings.HasPrefix(folder, "/") {
		panic("form.ToAsset: folder must start with /")
	}
	return func(f *Field) { f.AssetFolder = folder }
}

// File adds an upload field. Mail.Attach sends the files as
// attachments; ToAsset stores them as assets.
func (d *Definition) File(name string, options ...FieldOption) *Definition {
	d.add(name, KindFile, nil, options)
	field := d.byName[name]
	if len(field.Accept) == 0 {
		field.Accept = append([]string{}, defaultAccept...)
	}
	if field.MaxSize == 0 {
		field.MaxSize = DefaultMaxFileSize
	}
	if field.MaxFiles == 0 {
		field.MaxFiles = 1
	}
	return d
}

// HasFiles reports upload fields (multipart form).
func (d *Definition) HasFiles() bool {
	for _, field := range d.fields {
		if field.Kind == KindFile {
			return true
		}
	}
	return false
}

// MaxUploadBytes is the largest request the uploads of this form can
// produce.
func (d *Definition) MaxUploadBytes() int64 {
	var total int64
	for _, field := range d.fields {
		if field.Kind == KindFile {
			total += field.MaxSize * int64(field.MaxFiles)
		}
	}
	return total
}

func acceptList(field *Field) string {
	list := make([]string, len(field.Accept))
	for i, extension := range field.Accept {
		list[i] = "." + extension
	}
	return strings.Join(list, ",")
}

func readableAccept(field *Field) string {
	seen := map[string]bool{}
	var list []string
	for _, extension := range field.Accept {
		upper := strings.ToUpper(extension)
		if extension == "jpeg" {
			upper = "JPG"
		}
		if !seen[upper] {
			seen[upper] = true
			list = append(list, upper)
		}
	}
	sort.Strings(list)
	return strings.Join(list, ", ")
}

// HumanSize formats a byte count (5 MB, 512 KB).
func HumanSize(bytes int64) string {
	switch {
	case bytes >= 1<<20 && bytes%(1<<20) == 0:
		return strconv.FormatInt(bytes>>20, 10) + " MB"
	case bytes >= 1<<20:
		return strconv.FormatFloat(float64(bytes)/(1<<20), 'f', 1, 64) + " MB"
	case bytes >= 1<<10:
		return strconv.FormatInt(bytes>>10, 10) + " KB"
	}
	return strconv.FormatInt(bytes, 10) + " B"
}

// readFiles validates the uploads of one field. The content decides:
// the extension must be accepted and the bytes must match it.
func (d *Definition) readFiles(field *Field, headers []*multipart.FileHeader, locale Locale) ([]File, string) {
	if len(headers) > field.MaxFiles {
		return nil, d.message(field, locale, "file_count", strconv.Itoa(field.MaxFiles))
	}
	files := make([]File, 0, len(headers))
	for _, header := range headers {
		if header == nil || header.Filename == "" {
			continue
		}
		if header.Size > field.MaxSize {
			return nil, d.message(field, locale, "file_size", HumanSize(field.MaxSize))
		}
		extension := strings.ToLower(strings.TrimPrefix(path.Ext(header.Filename), "."))
		kind, accepted := uploadTypes[extension]
		if !accepted || !containsString(field.Accept, extension) {
			return nil, d.message(field, locale, "file_type", readableAccept(field))
		}
		data, err := readLimited(header, field.MaxSize)
		if err != nil {
			return nil, d.message(field, locale, "file_size", HumanSize(field.MaxSize))
		}
		if len(data) == 0 {
			return nil, d.message(field, locale, "file_invalid")
		}
		head := data
		if len(head) > 4096 {
			head = head[:4096]
		}
		// Text uploads (txt, csv) are validated whole: a magic-byte head
		// is not enough, and a multi-byte rune must not be split at 4096.
		content := head
		if kind.text {
			content = data
		}
		if !kind.check(content) || (kind.archive && !validArchive(data, extension)) {
			return nil, d.message(field, locale, "file_type", readableAccept(field))
		}
		if strings.HasPrefix(kind.mime, "image/") {
			config, _, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || config.Width < 1 || config.Height < 1 || config.Width > maxImagePixels/config.Height {
				return nil, d.message(field, locale, "file_invalid")
			}
		}
		files = append(files, File{
			Filename:    SafeFilename(header.Filename, extension),
			ContentType: kind.mime,
			Size:        int64(len(data)),
			Data:        data,
		})
	}
	if field.Required && len(files) == 0 {
		return nil, d.message(field, locale, "required")
	}
	return files, ""
}

func readLimited(header *multipart.FileHeader, limit int64) ([]byte, error) {
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file too large")
	}
	return data, nil
}

// SafeFilename keeps the base name with letters, digits, dot, dash
// and underscore (max. 100 characters) and the checked extension.
func SafeFilename(name, extension string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.TrimSuffix(name, path.Ext(name))
	replacer := strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss")
	name = replacer.Replace(name)
	var b strings.Builder
	dash := false
	for _, r := range name {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	clean := strings.Trim(b.String(), "-_.")
	if len(clean) > 100 {
		clean = strings.TrimRight(clean[:100], "-_")
	}
	if clean == "" {
		clean = "upload"
	}
	return clean + "." + extension
}

func containsString(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}
