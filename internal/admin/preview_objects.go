package admin

import (
	"context"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// previewObjectLister answers the object lookups of a studio preview
// with the rights of the editor: the public page reads all published
// objects, the preview only those the editor may view.
type previewObjectLister struct {
	objects render.ObjectLister
	access  core.UserAccess
}

func previewObjects(state *service.AppState, access core.UserAccess) render.ObjectLister {
	if access.IsAdmin {
		return state.Objects
	}
	return previewObjectLister{objects: state.Objects, access: access}
}

func (l previewObjectLister) visible(path string) bool {
	return l.access.Allows(core.ElementObject, path, core.RightView)
}

func (l previewObjectLister) ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	summary, err := l.objects.ObjectForTemplate(ctx, id, path)
	if err != nil || summary == nil || !l.visible(summary.Path) {
		return nil, err
	}
	return summary, nil
}

// maxPreviewScan bounds the objects one preview listing reads.
const maxPreviewScan = 2000

// ListForTemplate pages over the visible objects only, so neither the
// entries nor the total tell about others.
func (l previewObjectLister) ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	const batch = 100
	perPage, page := filter.PerPage, max(filter.Page, 1)
	if perPage < 1 {
		perPage = 10
	}
	perPage = min(perPage, batch)
	visible := []core.ObjectSummary{}
	for raw := 1; (raw-1)*batch < maxPreviewScan; raw++ {
		filter.Page, filter.PerPage = raw, batch
		found, err := l.objects.ListForTemplate(ctx, filter)
		if err != nil {
			return core.ObjectListPage{}, err
		}
		for _, item := range found.Items {
			if l.visible(item.Path) {
				visible = append(visible, item)
			}
		}
		if len(found.Items) < batch {
			break
		}
	}
	first := min((page-1)*perPage, len(visible))
	return core.ObjectListPage{
		Items: visible[first:min(first+perPage, len(visible))],
		Page:  page, PerPage: perPage, Total: int64(len(visible)),
		Pages: (len(visible) + perPage - 1) / perPage,
	}, nil
}
