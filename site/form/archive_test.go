package form

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestUploadArchive(t *testing.T) {
	archive := func(files map[string]string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for name, body := range files {
			f, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = f.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for ext, part := range map[string]string{"docx": "word/document.xml", "xlsx": "xl/workbook.xml", "pptx": "ppt/presentation.xml"} {
		data := archive(map[string]string{"[Content_Types].xml": "types", part: "document"})
		if !validArchive(data, ext) || !validArchive(data, "zip") || validArchive(data[:4], ext) {
			t.Error(ext)
		}
	}
	for _, ext := range []string{"odt", "ods"} {
		data := archive(map[string]string{"mimetype": uploadTypes[ext].mime, "content.xml": "text"})
		if !validArchive(data, ext) || validArchive(data, "docx") {
			t.Error(ext)
		}
	}
	plain := archive(map[string]string{"folder/example.txt": "hello"})
	if !validArchive(plain, "zip") || validArchive(plain, "xlsx") || validArchive(plain, "ods") {
		t.Error("archive type")
	}
	if validArchive(archive(map[string]string{"../example.txt": "text"}), "zip") {
		t.Error("non-local path")
	}
}
