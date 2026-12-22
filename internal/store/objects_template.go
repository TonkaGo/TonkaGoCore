package store

// Template object listings (ARCHITECTURE.md §6.2): dynamic filters and
// pagination for the page templates. This query cannot be expressed in
// sqlc (arbitrary conditions on jsonb fields), so the repo builds the
// WHERE with parameter placeholders only — every identifier is
// validated against a strict pattern, every value is a parameter.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// identifierPattern whitelists field names and order columns.
var identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// orderPattern whitelists "<identifier> [asc|desc]".
var orderPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*( (asc|desc))?$`)

// ListForTemplate runs one object listing for the page templates:
// published objects of one class, filtered, ordered, paginated.
func (r *Objects) ListForTemplate(ctx context.Context, filter core.ObjectListFilter) (core.ObjectListPage, error) {
	PageDependsOn(ctx, "objects")
	result := core.ObjectListPage{Page: filter.Page, PerPage: filter.PerPage}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return result, fmt.Errorf("begin template listing: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Resolve the class key first; unknown classes yield an empty page.
	queries := r.queries.WithTx(tx)
	class, err := queries.GetObjectClassByKey(ctx, filter.ClassKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return result, nil
		}
		return result, fmt.Errorf("resolve class %s: %w", filter.ClassKey, err)
	}

	classID := class.ID
	hasInheritance, err := queries.HasPublishedInheritedObjects(ctx, classID)
	if err != nil {
		return result, fmt.Errorf("check template inheritance: %w", err)
	}

	from := "objects"
	cte := ""
	args := []any{classID}
	if hasInheritance {
		var raw any
		decoder := json.NewDecoder(bytes.NewReader(class.Definition))
		decoder.UseNumber()
		if err := decoder.Decode(&raw); err != nil {
			return result, fmt.Errorf("decode template class definition: %w", err)
		}
		definition, err := fields.ParseClassDefinition(raw)
		if err != nil {
			return result, fmt.Errorf("parse template class definition: %w", err)
		}
		localized := make([]string, 0)
		for _, field := range definition.Fields {
			if field.Localized {
				localized = append(localized, field.Name)
			}
		}
		args = append(args, localized)
		invalidChain, err := queries.HasInvalidPublishedInheritanceChain(ctx, classID)
		if err != nil {
			return result, fmt.Errorf("check template inheritance chain: %w", err)
		}
		if invalidChain {
			return result, fmt.Errorf("%w: invalid inheritance chain", core.ErrConflict)
		}
		invalid, err := queries.HasInvalidPublishedInheritanceData(ctx, sqlc.HasInvalidPublishedInheritanceDataParams{
			ClassID: classID, LocalizedFields: localized,
		})
		if err != nil {
			return result, fmt.Errorf("validate template inheritance: %w", err)
		}
		if invalid {
			return result, fmt.Errorf("%w: invalid inherited object data", core.ErrConflict)
		}
		cte = templateInheritanceCTE
		from = "resolved_objects"
	}
	where := " class_id = $1 AND published = true AND type = 'object'"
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
	if err := tx.QueryRow(ctx, cte+"SELECT count(*) FROM "+from+" WHERE"+where, args...).Scan(&total); err != nil {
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
		switch column {
		case "id", "key", "path":
			order = column + " " + direction
		case "created_at", "updated_at", "published":
			// Template listings select only published rows and
			// expose updated_at; created_at/published ordering is
			// a no-op column-wise (falls back to id order) but is
			// accepted for parity with the studio grid.
			order = "id ASC"
			if column == "updated_at" {
				order = "updated_at " + direction
			}
		default:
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
	rows, err := tx.Query(ctx, cte+`SELECT id, key, path, data, updated_at, inherit_parent FROM `+from+` WHERE`+where+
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
		if err := rows.Scan(&item.ID, &item.Key, &item.Path, &data, &updated, &item.InheritParent); err != nil {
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
	rows.Close()
	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("commit template listing: %w", err)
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

const templateInheritanceCTE = `WITH RECURSIVE resolved_objects
	(id, parent_id, key, path, type, class_id, published, data, updated_at, inherit_parent) AS (
	SELECT id, parent_id, key, path, type, class_id, published, data, updated_at, false
	FROM objects
	WHERE class_id = $1 AND published AND type = 'object' AND NOT inherit_parent
	UNION ALL
	SELECT child.id, child.parent_id, child.key, child.path, child.type, child.class_id, child.published,
		parent.data || child.data || COALESCE((
			SELECT jsonb_object_agg(entry.key,
				CASE WHEN jsonb_typeof(parent.data -> entry.key) = 'object'
					THEN (parent.data -> entry.key) || entry.value ELSE entry.value END)
			FROM jsonb_each(child.data) AS entry
			WHERE entry.key = ANY($2::text[]) AND jsonb_typeof(entry.value) = 'object'
		), '{}'::jsonb), child.updated_at, child.inherit_parent
	FROM resolved_objects parent JOIN objects child ON child.parent_id = parent.id
	WHERE child.class_id = $1 AND child.published AND child.type = 'object' AND child.inherit_parent
) `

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
func (r *Objects) ListForStudio(ctx context.Context, access core.UserAccess, filter core.ObjectGridFilter) (core.ObjectListPage, error) {
	return r.listWorkingForStudio(ctx, access, filter)
}

// ObjectForTemplate returns one published object by id or path
// (nil when missing or unpublished).
func (r *Objects) ObjectForTemplate(ctx context.Context, id *int64, path string) (*core.ObjectSummary, error) {
	if id != nil {
		PageDependsOn(ctx, "objects", *id)
	} else {
		PageDependsOn(ctx, "objects")
	}
	var (
		item     core.ObjectSummary
		classID  int64
		data     []byte
		updated  time.Time
		inherits bool
	)
	var err error
	if id != nil {
		err = r.pool.QueryRow(ctx,
			`SELECT o.id, o.key, o.path, o.class_id, o.data, o.updated_at, c.key, o.inherit_parent
			 FROM objects o JOIN object_classes c ON c.id = o.class_id
			 WHERE o.id = $1 AND o.published = true AND o.type = 'object'`, *id,
		).Scan(&item.ID, &item.Key, &item.Path, &classID, &data, &updated, &item.ClassKey, &inherits)
	} else {
		err = r.pool.QueryRow(ctx,
			`SELECT o.id, o.key, o.path, o.class_id, o.data, o.updated_at, c.key, o.inherit_parent
			 FROM objects o JOIN object_classes c ON c.id = o.class_id
			 WHERE o.path = $1 AND o.published = true AND o.type = 'object'`, path,
		).Scan(&item.ID, &item.Key, &item.Path, &classID, &data, &updated, &item.ClassKey, &inherits)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("object for template: %w", err)
	}
	if inherits {
		PageDependsOn(ctx, "objects")
		filter := core.ObjectListFilter{ClassKey: item.ClassKey, ID: &item.ID, Page: 1, PerPage: 1}
		if id == nil {
			filter.Path = path
		}
		page, err := r.ListForTemplate(ctx, filter)
		if err != nil {
			return nil, fmt.Errorf("resolve template object: %w", err)
		}
		if len(page.Items) == 0 {
			return nil, nil
		}
		return &page.Items[0], nil
	}
	item.Published = true
	item.Data = json.RawMessage(data)
	item.UpdatedAt = updated
	return &item, nil
}
