package service

import (
	"context"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// PageContent is what page and form controllers use to read and change
// content.
type PageContent struct {
	Objects   site.Objects
	Assets    site.Assets
	Documents site.Documents
}

// NewPageContent builds the content access of one request in the language of
// its page. The services check the content, not the visitor's rights.
func NewPageContent(objects *ObjectService, assets *AssetService, documents *DocumentService, dependencies *DependenciesService, language string) PageContent {
	return PageContent{
		Objects:   NewPageObjects(objects, language),
		Assets:    NewPageAssets(assets, dependencies, language),
		Documents: NewPageDocuments(documents, dependencies),
	}
}

// ReadOnly refuses every change with site.ErrReadOnly. Previews and e-mails
// are rendered any number of times and must not leave anything behind.
func (c PageContent) ReadOnly() PageContent {
	if c.Objects != nil {
		c.Objects = readOnlyObjects{c.Objects}
	}
	if c.Assets != nil {
		c.Assets = readOnlyAssets{c.Assets}
	}
	if c.Documents != nil {
		c.Documents = readOnlyDocuments{c.Documents}
	}
	return c
}

type readOnlyObjects struct{ site.ObjectReader }

func (readOnlyObjects) Create(context.Context, string, string, map[string]any, ...site.CreateOption) (site.CreatedObject, error) {
	return site.CreatedObject{}, site.ErrReadOnly
}
func (readOnlyObjects) Update(context.Context, int64, map[string]any) error { return site.ErrReadOnly }
func (readOnlyObjects) Replace(context.Context, int64, map[string]any) error {
	return site.ErrReadOnly
}
func (readOnlyObjects) Delete(context.Context, int64) error    { return site.ErrReadOnly }
func (readOnlyObjects) Publish(context.Context, int64) error   { return site.ErrReadOnly }
func (readOnlyObjects) Unpublish(context.Context, int64) error { return site.ErrReadOnly }
func (readOnlyObjects) EnsureFolder(context.Context, string) (int64, error) {
	return 0, site.ErrReadOnly
}

type readOnlyAssets struct{ assets site.Assets }

func (r readOnlyAssets) ByPath(ctx context.Context, path string) (*site.Asset, error) {
	return r.assets.ByPath(ctx, path)
}
func (readOnlyAssets) Create(context.Context, string, []byte, ...site.CreateOption) (site.CreatedAsset, error) {
	return site.CreatedAsset{}, site.ErrReadOnly
}
func (readOnlyAssets) Update(context.Context, int64, map[string]any) error { return site.ErrReadOnly }
func (readOnlyAssets) Replace(context.Context, int64, []byte) error        { return site.ErrReadOnly }
func (readOnlyAssets) Delete(context.Context, int64) error                 { return site.ErrReadOnly }

type readOnlyDocuments struct{ documents site.Documents }

func (r readOnlyDocuments) ByPath(ctx context.Context, path string) (*site.StoredDocument, error) {
	return r.documents.ByPath(ctx, path)
}
func (readOnlyDocuments) Create(context.Context, string, string, map[string]any, ...site.CreateOption) (site.CreatedDocument, error) {
	return site.CreatedDocument{}, site.ErrReadOnly
}
func (readOnlyDocuments) Update(context.Context, int64, map[string]any) error {
	return site.ErrReadOnly
}
func (readOnlyDocuments) Delete(context.Context, int64) error    { return site.ErrReadOnly }
func (readOnlyDocuments) Publish(context.Context, int64) error   { return site.ErrReadOnly }
func (readOnlyDocuments) Unpublish(context.Context, int64) error { return site.ErrReadOnly }
