package render

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// PropertyValue is the template-facing form of one resolved element
// property ({{ .Doc.Property "key" }}). Reference-typed properties
// resolve to their target element; folder references additionally
// carry their direct children for looping:
//
//	{{ with .Doc.Property "gallery" }}
//	  {{ range .Children }}<img src="{{ .Path }}">{{ end }}
//	{{ end }}
type PropertyValue struct {
	Key         string
	Type        string
	Data        string
	Inheritable bool

	// ID is the referenced element id (reference types only).
	ID int64
	// IsFolder reports whether the reference points at a folder.
	IsFolder bool
	// Path is the resolved target path (reference types only).
	Path string
	// Asset is set for asset references (files and folders).
	Asset *TemplateAsset
	// Children lists the direct children of folder references
	// (assets for asset folders, documents for document folders,
	// objects for object folders).
	Children []PropertyChild
}

// PropertyChild is one direct child of a folder reference.
type PropertyChild struct {
	ID        int64
	Key       string
	Path      string
	Type      string
	Published bool
}

// propertyResolver is wired by the caller (web/admin render paths)
// when the element services are available.
type propertyResolver func(ctx context.Context, key string) (*PropertyValue, error)

func (v *DocumentView) SetPropertyResolver(resolver propertyResolver) {
	v.propertyResolver = resolver
}

func (v *DocumentView) property(key string) (*PropertyValue, error) {
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("property key is required")
	}
	if v.propertyResolver == nil {
		return nil, fmt.Errorf("property %q unavailable in this render", key)
	}
	return v.propertyResolver(v.ctx, key)
}

// ParsePropertyID reads a reference id from stored property data.
func ParsePropertyID(data string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(data), 10, 64)
	return id, err == nil && id >= 1
}

var _ = core.ElementProperty{}
