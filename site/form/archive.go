package form

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"path"
	"strings"
)

// Check the directory in memory. Only read the short OpenDocument media
// type. Never extract entries or trust declared sizes as allocation sizes.
func validArchive(data []byte, extension string) bool {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) == 0 || len(z.File) > 10000 {
		return false
	}
	remaining := uint64(512 << 20)
	entries := make(map[string]*zip.File, len(z.File))
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") || (!f.Mode().IsRegular() && !f.Mode().IsDir()) || f.UncompressedSize64 > remaining {
			return false
		}
		remaining -= f.UncompressedSize64
		if extension != "zip" && strings.EqualFold(path.Base(name), "vbaProject.bin") {
			return false
		}
		// OpenDocument macros live under Basic/ and Scripts/; reject them
		// so a macro document cannot reach a mailbox as a form attachment.
		if extension == "odt" || extension == "ods" {
			if first, _, _ := strings.Cut(name, "/"); strings.EqualFold(first, "Basic") || strings.EqualFold(first, "Scripts") {
				return false
			}
		}
		if f.Mode().IsRegular() {
			if entries[name] != nil && extension != "zip" {
				return false
			}
			entries[name] = f
		}
	}
	switch extension {
	case "zip":
		return true
	case "odt", "ods":
		m := entries["mimetype"]
		if m == nil || entries["content.xml"] == nil {
			return false
		}
		r, err := m.Open()
		if err != nil {
			return false
		}
		want := uploadTypes[extension].mime
		b, err := io.ReadAll(io.LimitReader(r, int64(len(want)+1)))
		closeErr := r.Close()
		return err == nil && closeErr == nil && string(b) == want
	default:
		main := map[string]string{"docx": "word/document.xml", "xlsx": "xl/workbook.xml", "pptx": "ppt/presentation.xml"}
		return entries["[Content_Types].xml"] != nil && entries[main[extension]] != nil
	}
}
