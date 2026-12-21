package service

import (
	"bytes"
	"io"
	"testing"
)

func TestUploadStreamBoundaries(t *testing.T) {
	for _, size := range []int{511, 8192, 32768, 32769, 1 << 20, 1<<20 + 4096} {
		data := bytes.Repeat([]byte("a"), size)
		stream, head, _, _, _, err := prepareUploadStream(bytes.NewReader(data), "txt")
		if err != nil {
			t.Fatal(size, err)
		}
		all, err := io.ReadAll(stream)
		if err != nil || !bytes.Equal(all, data) || len(head) != min(size, 1<<20) {
			t.Fatalf("upload size %d, head %d: %v", size, len(head), err)
		}
	}
}

func BenchmarkUploadHead(b *testing.B) {
	data := make([]byte, 8<<20)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_, _, _, _, _, err := prepareUploadStream(bytes.NewReader(data), "bin")
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestUploadSVGDetection(t *testing.T) {
	for _, data := range []string{"<SVG/>", "   <?XML version='1.0'?>", string([]byte{0xef, 0xbb, 0xbf}) + "   <SvG/>"} {
		if !isSVGContent([]byte(data), "application/octet-stream") {
			t.Fatal("SVG prefix missed")
		}
	}
	if !isSVGContent([]byte("<!-- sample --> <SVG/>"), "text/xml") {
		t.Fatal("embedded XML tag missed")
	}
}
