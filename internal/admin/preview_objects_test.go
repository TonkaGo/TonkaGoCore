package admin

import (
	"context"
	"fmt"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

type listedObjects []core.ObjectSummary

func (l listedObjects) ListForTemplate(_ context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	first := min((filter.Page-1)*filter.PerPage, len(l))
	return core.ObjectListPage{Items: l[first:min(first+filter.PerPage, len(l))], Total: int64(len(l))}, nil
}

func (l listedObjects) ObjectForTemplate(_ context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	for _, item := range l {
		if (id != nil && item.ID == *id) || item.Path == path {
			return &item, nil
		}
	}
	return nil, nil
}

// The preview lists and resolves only objects the editor may view.
func TestPreviewObjectsFollowRights(t *testing.T) {
	var objects listedObjects
	for i := range 150 {
		objects = append(objects, core.ObjectSummary{ID: int64(i + 1), Path: fmt.Sprintf("/secret/%d", i)})
	}
	objects = append(objects, core.ObjectSummary{ID: 200, Path: "/open/a"}, core.ObjectSummary{ID: 201, Path: "/open/b"})
	lister := previewObjectLister{objects: objects, access: core.UserAccess{UserID: 2, Workspaces: []core.WorkspaceGrant{
		{ElementType: core.ElementObject, PathPrefix: "/open", Rights: core.PathRights{List: true, View: true}},
	}}}
	page, err := lister.ListForTemplate(t.Context(), core.ObjectListFilter{Page: 2, PerPage: 1})
	if err != nil || page.Total != 2 || page.Pages != 2 || len(page.Items) != 1 || page.Items[0].ID != 201 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	hidden, visible := int64(1), int64(200)
	if object, err := lister.ObjectForTemplate(t.Context(), &hidden, ""); err != nil || object != nil {
		t.Fatalf("hidden object = %+v, %v", object, err)
	}
	if object, err := lister.ObjectForTemplate(t.Context(), &visible, ""); err != nil || object == nil {
		t.Fatalf("visible object = %+v, %v", object, err)
	}
}
