package store

// Template object listings (ARCHITECTURE.md §6.2): dynamic filters and
// pagination for the page templates. This query cannot be expressed in
// sqlc (arbitrary conditions on jsonb fields), so the repo builds the
// WHERE with parameter placeholders only — every identifier is
// validated against a strict pattern, every value is a parameter.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tonkago/tonkago/internal/core"
)

// identifierPattern whitelists field names and order columns.
var identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// orderPattern whitelists "<identifier> [asc|desc]".
var orderPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*( (asc|desc))?$`)

// ListForTemplate runs one object listing for the page templates:
// published objects of one class, filtered, ordered, paginated.
func (r *Objects) ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	result := core.ObjectListPage{Page: filter.Page, PerPage: filter.PerPage}

	// Resolve the class key first; unknown classes yield an empty page.
	var classID int64
	err := r.pool.QueryRow(ctx,
		"SELECT id FROM object_classes WHERE key = $1", filter.ClassKey,
	).Scan(&classID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return result, nil
		}
		return result, fmt.Errorf("resolve class %s: %w", filter.ClassKey, err)
	}

	where := " class_id = $1 AND published = true AND type = 'object'"
	args := []any{classID}
	condition := func(expression string, value any) {
		args = append(args, value)
		where += fmt.Sprintf(" AND %s = $%d", expression, len(args))
	}

	if filter.ID != nil {
		condition("id", *filter.ID)
	}
	if filter.ParentID != nil {
		condition("parent_id", *filter.ParentID)
	}
	if filter.Path != "" {
		condition("path", filter.Path)
	}
	for _, field := range filter.Fields {
		if !identifierPattern.MatchString(field.Field) {
			continue
		}
		if field.Like {
			args = append(args, "%"+field.Value+"%")
			where += fmt.Sprintf(" AND data->>'%s' ILIKE $%d", field.Field, len(args))
		} else {
			condition(fmt.Sprintf("data->>'%s'", field.Field), field.Value)
		}
	}

	// Total for the pagination metadata.
	var total int64
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM objects WHERE"+where, args...).Scan(&total); err != nil {
		return result, fmt.Errorf("count objects: %w", err)
	}
	result.Total = total

	// Order: identifier with optional direction (validated), jsonb
	// fields order by their text value.
	order := "id ASC"
	if orderPattern.MatchString(filter.Order) {
		parts := splitOrder(filter.Order)
		column := parts[0]
		direction := "ASC"
		if len(parts) > 1 && parts[1] == "desc" {
			direction = "DESC"
		}
		if column == "id" || column == "key" || column == "path" {
			order = column + " " + direction
		} else {
			order = fmt.Sprintf("data->>'%s' %s", column, direction)
		}
	}

	perPage := filter.PerPage
	if perPage < 1 {
		perPage = 10
	}
	if perPage > 100 {
		perPage = 100
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * perPage

	args = append(args, perPage, offset)
	rows, err := r.pool.Query(ctx, `SELECT id, key, path, data, updated_at FROM objects WHERE`+where+
		fmt.Sprintf(" ORDER BY %s LIMIT $%d OFFSET $%d", order, len(args)-1, len(args)), args...)
	if err != nil {
		return result, fmt.Errorf("list objects: %w", err)
	}
	defer rows.Close()

	result.Items = []core.ObjectSummary{}
	for rows.Next() {
		var (
			item    core.ObjectSummary
			data    []byte
			updated time.Time
		)
		if err := rows.Scan(&item.ID, &item.Key, &item.Path, &data, &updated); err != nil {
			return result, fmt.Errorf("scan object summary: %w", err)
		}
		item.ClassKey = filter.ClassKey
		item.Published = true
		item.Data = json.RawMessage(data)
		item.UpdatedAt = updated
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("iterate objects: %w", err)
	}

	result.Page = page
	result.PerPage = perPage
	pages := int(total) / perPage
	if int(total)%perPage > 0 {
		pages++
	}
	result.Pages = pages
	return result, nil
}

// ObjectSummary is aliased here only for readability of the scan loop.
type ObjectSummary = core.ObjectSummary

func splitOrder(order string) []string {
	parts := []string{}
	current := ""
	for _, char := range order {
		if char == ' ' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
			continue
		}
		current += string(char)
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

// ListForStudio runs the studio object grid: objects of one class (or
// all), search across key/path/data, published filter, order and
// pagination. Unlike the template listing it also serves unpublished
// objects and exposes created_at/published.
func (r *Objects) ListForStudio(ctx context.Context, filter core.ObjectGridFilter) (core.ObjectListPage, error) {
	result := core.ObjectListPage{Page: filter.Page, PerPage: filter.PerPage}

	where := " o.type = 'object'"
	args := []any{}

	if filter.ClassKey != "" {
		var classID int64
		err := r.pool.QueryRow(ctx,
			"SELECT id FROM object_classes WHERE key = $1", filter.ClassKey,
		).Scan(&classID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return result, nil
			}
			return result, fmt.Errorf("resolve class %s: %w", filter.ClassKey, err)
		}
		args = append(args, classID)
		where += fmt.Sprintf(" AND o.class_id = $%d", len(args))
	}
	if filter.Published != nil {
		args = append(args, *filter.Published)
		where += fmt.Sprintf(" AND o.published = $%d", len(args))
	}
	if filter.Query != "" {
		args = append(args, "%"+filter.Query+"%")
		where += fmt.Sprintf(" AND (o.key ILIKE $%d OR o.path ILIKE $%d OR o.data::text ILIKE $%d)", len(args), len(args), len(args))
	}

	// Total for the pagination metadata.
	var total int64
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM objects o WHERE"+where, args...).Scan(&total); err != nil {
		return result, fmt.Errorf("count objects: %w", err)
	}
	result.Total = total

	// Order: whitelist of identity columns, timestamps and jsonb fields.
	order := "o.key ASC"
	if orderPattern.MatchString(filter.Order) {
		parts := splitOrder(filter.Order)
		column, direction := parts[0], "ASC"
		if len(parts) > 1 && parts[1] == "desc" {
			direction = "DESC"
		}
		switch column {
		case "id", "key", "path", "created_at", "updated_at":
			order = "o." + column + " " + direction
		default:
			order = fmt.Sprintf("o.data->>'%s' %s", column, direction)
		}
	}

	perPage := filter.PerPage
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	offset := (page - 1) * perPage

	args = append(args, perPage, offset)
	rows, err := r.pool.Query(ctx, `SELECT o.id, o.key, o.path, c.key, o.published, o.data, o.created_at, o.updated_at
		FROM objects o JOIN object_classes c ON c.id = o.class_id WHERE`+where+
		fmt.Sprintf(" ORDER BY %s LIMIT $%d OFFSET $%d", order, len(args)-1, len(args)), args...)
	if err != nil {
		return result, fmt.Errorf("list objects: %w", err)
	}
	defer rows.Close()

	result.Items = []core.ObjectSummary{}
	for rows.Next() {
		var (
			item      core.ObjectSummary
			data      []byte
			createdAt time.Time
			updatedAt time.Time
		)
		if err := rows.Scan(&item.ID, &item.Key, &item.Path, &item.ClassKey, &item.Published, &data, &createdAt, &updatedAt); err != nil {
			return result, fmt.Errorf("scan object row: %w", err)
		}
		item.Data = json.RawMessage(data)
		item.CreatedAt = createdAt
		item.UpdatedAt = updatedAt
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("iterate objects: %w", err)
	}

	result.Page = page
	result.PerPage = perPage
	pages := int(total) / perPage
	if int(total)%perPage > 0 {
		pages++
	}
	result.Pages = pages
	return result, nil
}

// ObjectForTemplate returns one published object by id or path
// (nil when missing or unpublished).
func (r *Objects) ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	var (
		item    core.ObjectSummary
		classID int64
		data    []byte
		updated time.Time
	)
	var err error
	if id != nil {
		err = r.pool.QueryRow(ctx,
			`SELECT o.id, o.key, o.path, o.class_id, o.data, o.updated_at, c.key
			 FROM objects o JOIN object_classes c ON c.id = o.class_id
			 WHERE o.id = $1 AND o.published = true AND o.type = 'object'`, *id,
		).Scan(&item.ID, &item.Key, &item.Path, &classID, &data, &updated, &item.ClassKey)
	} else {
		err = r.pool.QueryRow(ctx,
			`SELECT o.id, o.key, o.path, o.class_id, o.data, o.updated_at, c.key
			 FROM objects o JOIN object_classes c ON c.id = o.class_id
			 WHERE o.path = $1 AND o.published = true AND o.type = 'object'`, path,
		).Scan(&item.ID, &item.Key, &item.Path, &classID, &data, &updated, &item.ClassKey)
	}
	if err != nil {
		if err.Error() == "no rows in result set" {
			return nil, nil
		}
		return nil, fmt.Errorf("object for template: %w", err)
	}
	item.Published = true
	item.Data = json.RawMessage(data)
	item.UpdatedAt = updated
	return &item, nil
}
