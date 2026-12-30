package bundle

import "context"

// DocumentIterator is an optional host extension for full reports.
type DocumentIterator interface {
	EachDocument(context.Context, Access, DocumentFilter, func(Document) bool) error
}

// EachDocument visits visible matches in path order. Page and PerPage are
// ignored. Return false to stop. The traversal is not a database snapshot.
// Hosts without DocumentIterator use the existing paginated API.
func EachDocument(ctx context.Context, host Host, access Access, filter DocumentFilter, visit func(Document) bool) error {
	if host == nil || visit == nil {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	filter.Page, filter.PerPage = 1, 500
	if it, ok := host.(DocumentIterator); ok {
		return it.EachDocument(ctx, access, filter, visit)
	}
	var seen int64
	for {
		page, err := host.ListDocuments(ctx, access, filter)
		if err != nil {
			return err
		}
		for _, item := range page.Items {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !visit(item) {
				return nil
			}
		}
		seen += int64(len(page.Items))
		if len(page.Items) == 0 || seen >= page.Total {
			return nil
		}
		filter.Page++
	}
}

// EditableBatchSize bounds the number of IDs in a single request.
const EditableBatchSize = 100

// EditableBatchHost optionally provides saved working content in bulk.
// A draft replaces the whole live set. Missing, moved, unreadable and
// empty documents all yield no entry. Fields are ordered by name.
type EditableBatchHost interface {
	DocumentEditablesBatch(context.Context, Access, []int64) (map[int64][]Editable, error)
}

// PublishedContentHost reads live document values after checking view rights.
// A missing or unpublished document has a nil result. Specify either ID or path.
type PublishedContentHost interface {
	PublishedDocument(context.Context, Access, int64, string) (*Document, []Editable, error)
}
