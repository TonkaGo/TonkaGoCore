package store

import (
	"context"
	"fmt"
	"path"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/jackc/pgx/v5"
)

// lockMove locks the moved row and its new parent inside the move
// transaction and checks that both are still where the service's rights
// and cycle checks saw them: a concurrent move or rename in between
// would otherwise rewrite paths from a stale state (or form a cycle).
func lockMove(ctx context.Context, tx pgx.Tx, table string, id int64, parentID *int64, newPath, oldPath string) error {
	switch table {
	case "documents", "objects", "assets":
	default:
		return fmt.Errorf("lock move: unknown table %q", table)
	}
	var currentPath string
	if err := tx.QueryRow(ctx, "SELECT path FROM "+table+" WHERE id = $1 FOR UPDATE", id).Scan(&currentPath); err != nil {
		return mapError(err)
	}
	if currentPath != oldPath {
		return fmt.Errorf("%w: The element has been moved in the meantime, please try again", core.ErrConflict)
	}
	if parentID == nil {
		return nil
	}
	var parentPath string
	if err := tx.QueryRow(ctx, "SELECT path FROM "+table+" WHERE id = $1 FOR SHARE", *parentID).Scan(&parentPath); err != nil {
		return mapError(err)
	}
	if path.Dir(newPath) != parentPath {
		return fmt.Errorf("%w: Target folder has been moved in the meantime, please try again", core.ErrConflict)
	}
	return nil
}
