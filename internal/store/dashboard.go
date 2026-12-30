package store

// Read-only overview figures for the studio dashboard.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Dashboard reads the dashboard figures.
type Dashboard struct {
	pool *pgxpool.Pool
}

func NewDashboard(pool *pgxpool.Pool) *Dashboard {
	return &Dashboard{pool: pool}
}

// ElementCount is the number of elements of one kind and how many are published.
type ElementCount struct {
	Total     int64
	Published int64
}

// AssetTypeUsage is the file count and current size of one asset type.
type AssetTypeUsage struct {
	Type  string
	Count int64
	Bytes int64
}

// RecentElement is one recently changed element.
type RecentElement struct {
	Kind      string
	ID        int64
	Name      string
	Path      string
	Type      string
	Published bool
	UpdatedAt time.Time
}

// PendingSchedule is one not yet executed publish/unpublish schedule.
type PendingSchedule struct {
	Kind        string
	ID          int64
	Path        string
	Action      string
	ScheduledAt time.Time
	Failed      bool
}

// DocumentCounts counts documents without folders.
func (d *Dashboard) DocumentCounts(ctx context.Context) (ElementCount, error) {
	var count ElementCount
	err := d.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE published) FROM documents WHERE type <> 'folder'`).Scan(&count.Total, &count.Published)
	return count, err
}

// ObjectCounts counts objects without folders.
func (d *Dashboard) ObjectCounts(ctx context.Context) (ElementCount, error) {
	var count ElementCount
	err := d.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE published) FROM objects WHERE type <> 'folder'`).Scan(&count.Total, &count.Published)
	return count, err
}

// ClassCount counts the object classes.
func (d *Dashboard) ClassCount(ctx context.Context) (int64, error) {
	var count int64
	err := d.pool.QueryRow(ctx, `SELECT count(*) FROM object_classes`).Scan(&count)
	return count, err
}

// TableSize is the size of one table including indexes and long values.
type TableSize struct {
	Name  string
	Bytes int64
}

// DatabaseSize is the size of the current database on disk.
func (d *Dashboard) DatabaseSize(ctx context.Context) (int64, error) {
	var bytes int64
	err := d.pool.QueryRow(ctx, `SELECT pg_database_size(current_database())`).Scan(&bytes)
	return bytes, err
}

// LargestTables lists the largest tables of the current database.
func (d *Dashboard) LargestTables(ctx context.Context, limit int) ([]TableSize, error) {
	rows, err := d.pool.Query(ctx, `
SELECT c.relname::text, COALESCE(pg_total_relation_size(c.oid), 0)::bigint
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'm') AND n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\_%'
ORDER BY 2 DESC, 1
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tables []TableSize
	for rows.Next() {
		var table TableSize
		if err := rows.Scan(&table.Name, &table.Bytes); err != nil {
			return nil, err
		}
		tables = append(tables, table)
	}
	return tables, rows.Err()
}

// AssetUsageByType groups the asset files (no folders) by type.
func (d *Dashboard) AssetUsageByType(ctx context.Context) ([]AssetTypeUsage, error) {
	rows, err := d.pool.Query(ctx, `SELECT type, count(*), COALESCE(sum(size_bytes), 0)::bigint FROM assets WHERE type <> 'folder' GROUP BY type ORDER BY 3 DESC, 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var usage []AssetTypeUsage
	for rows.Next() {
		var item AssetTypeUsage
		if err := rows.Scan(&item.Type, &item.Count, &item.Bytes); err != nil {
			return nil, err
		}
		usage = append(usage, item)
	}
	return usage, rows.Err()
}

// Recent returns the most recently changed elements across all kinds
// (folders left out); the service filters them by view rights.
func (d *Dashboard) Recent(ctx context.Context, limit int) ([]RecentElement, error) {
	rows, err := d.pool.Query(ctx, `
SELECT kind, id, name, path, type, published, updated_at FROM (
  SELECT 'document' AS kind, id, key AS name, path, type, published, updated_at FROM documents WHERE type <> 'folder'
  UNION ALL SELECT 'object', id, key, path, type, published, updated_at FROM objects WHERE type <> 'folder'
  UNION ALL SELECT 'asset', id, filename, path, type, false, updated_at FROM assets WHERE type <> 'folder'
) changed
ORDER BY updated_at DESC, id DESC
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []RecentElement
	for rows.Next() {
		var item RecentElement
		if err := rows.Scan(&item.Kind, &item.ID, &item.Name, &item.Path, &item.Type, &item.Published, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// PendingSchedules lists the schedules that have not run yet (the next
// ones first); a schedule with an error stays in the list as failed.
func (d *Dashboard) PendingSchedules(ctx context.Context, limit int) ([]PendingSchedule, error) {
	rows, err := d.pool.Query(ctx, `
SELECT s.element_kind, s.element_id, COALESCE(doc.path, obj.path, ''), s.action, s.scheduled_at, COALESCE(s.error, '') <> ''
FROM element_schedules s
LEFT JOIN documents doc ON s.element_kind = 'document' AND doc.id = s.element_id
LEFT JOIN objects obj ON s.element_kind = 'object' AND obj.id = s.element_id
WHERE s.executed_at IS NULL
ORDER BY s.scheduled_at
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []PendingSchedule
	for rows.Next() {
		var item PendingSchedule
		if err := rows.Scan(&item.Kind, &item.ID, &item.Path, &item.Action, &item.ScheduledAt, &item.Failed); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
