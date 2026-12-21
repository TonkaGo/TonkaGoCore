package bundle

import (
	"context"
	"fmt"
)

// InvalidatePage marks a document's shared and static HTML stale. Pass
// the same transaction that writes the bundle data whenever possible.
// The caller must authorize the change and select the affected page.
func InvalidatePage(ctx context.Context, db DB, documentID int64) error {
	if documentID < 1 || db == nil {
		return fmt.Errorf("page invalidation requires a database and positive document ID")
	}
	_, err := db.Exec(ctx, "SELECT public.touch_page_cache($1)", fmt.Sprintf("doc:%d", documentID))
	return err
}
