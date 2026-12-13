package render

import (
	"context"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
)

func TestPropertyFolderChildren(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, func(assetID, thumbnail string) string {
		return "/asset/" + assetID
	}, false, nil)
	view.SetPropertyResolver(func(_ context.Context, key string) (*PropertyValue, error) {
		if key != "gallery" {
			return nil, nil
		}
		return &PropertyValue{
			Key: "gallery", Type: "asset", Data: "7", ID: 7, IsFolder: true, Path: "/gallery",
			Children: []PropertyChild{
				{ID: 1, Key: "a.jpg", Path: "/gallery/a.jpg", Type: "image"},
				{ID: 2, Key: "b.jpg", Path: "/gallery/b.jpg", Type: "image"},
			},
		}, nil
	})

	value, err := view.property("gallery")
	if err != nil {
		t.Fatalf("property: %v", err)
	}
	if value == nil || !value.IsFolder || len(value.Children) != 2 {
		t.Fatalf("value = %+v", value)
	}
	if value.Children[1].Path != "/gallery/b.jpg" {
		t.Fatalf("child path = %q", value.Children[1].Path)
	}
}

func TestPropertyMissingResolver(t *testing.T) {
	view := NewDocumentView(context.Background(), nil, nil, nil, nil, false, nil)
	if _, err := view.property("x"); err == nil {
		t.Fatal("expected error without resolver")
	}
}

var _ = core.ElementProperty{}
