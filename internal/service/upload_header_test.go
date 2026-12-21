package service

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"io"
	"testing"
)

func TestUploadImageHeader(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	stream, _, kind, w, h, err := prepareUploadStream(bytes.NewReader(data), "PNG")
	if err != nil || kind != "image/png" || w == nil || h == nil || *w != 8 || *h != 4 {
		t.Fatalf("valid image: %v", err)
	}
	got, err := io.ReadAll(stream)
	if err != nil || !bytes.Equal(data, got) {
		t.Fatal("changed original")
	}
	large := bytes.Clone(data)
	binary.BigEndian.PutUint32(large[16:], 20000)
	binary.BigEndian.PutUint32(large[20:], 10000)
	binary.BigEndian.PutUint32(large[29:], crc32.ChecksumIEEE(large[12:29]))
	if _, err := png.DecodeConfig(bytes.NewReader(large)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ext  string
		body []byte
	}{
		{"jpg", data}, {"pdf", data}, {"png", data[:12]}, {"txt", large}, {"png", large}, {"webp", []byte("text")},
	} {
		if _, _, _, _, _, err := prepareUploadStream(bytes.NewReader(tc.body), tc.ext); err == nil {
			t.Errorf("accepted %s (%d bytes)", tc.ext, len(tc.body))
		}
	}
}
