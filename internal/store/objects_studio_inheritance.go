package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/core/fields"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// passwordFieldNames lists the password-typed field names of all
// classes (never nil: a NULL array would void the search filter).
func passwordFieldNames(definitions map[int64]json.RawMessage) []string {
	names := []string{}
	for _, raw := range definitions {
		var definition struct {
			Fields []struct {
				Name string           `json:"name"`
				Type fields.FieldType `json:"type"`
			} `json:"fields"`
		}
		if json.Unmarshal(raw, &definition) != nil {
			continue
		}
		for _, field := range definition.Fields {
			if field.Type == fields.FieldPassword && !slices.Contains(names, field.Name) {
				names = append(names, field.Name)
			}
		}
	}
	return names
}

type studioInheritanceNode struct {
	id       int64
	parentID *int64
	classID  int64
	path     string
	inherits bool
}

// The dynamic listing has the same validated ordering and parameterized
// filters as the template listing. Only IDs and paths are loaded into Go for
// the shared workspace-rights resolver; data filtering stays in PostgreSQL.
func (r *Objects) listWorkingForStudio(ctx context.Context, access core.UserAccess, filter core.ObjectGridFilter) (core.ObjectListPage, error) {
	result := core.ObjectListPage{Page: filter.Page, PerPage: filter.PerPage}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return result, fmt.Errorf("begin studio object listing: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The grid filters by free text over working data: bound the work
	// of one listing so a request cannot hold a connection for long.
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '15s'"); err != nil {
		return result, fmt.Errorf("limit studio object listing: %w", err)
	}
	queries := r.queries.WithTx(tx)
	classes, err := queries.ListObjectClasses(ctx)
	if err != nil {
		return result, fmt.Errorf("load studio object classes: %w", err)
	}
	definitions := make(map[int64]json.RawMessage, len(classes))
	for _, class := range classes {
		definitions[class.ID] = class.Definition
	}
	passwordKeys := passwordFieldNames(definitions)
	order := "o.key ASC"
	// Tags and field conditions narrow the resolved rows, not the metadata page.
	usePageIDs := filter.Query == "" && filter.TagID == 0 && len(filter.Conditions) == 0
	if orderPattern.MatchString(filter.Order) {
		parts := splitOrder(filter.Order)
		column, direction := parts[0], "ASC"
		if len(parts) > 1 && parts[1] == "desc" {
			direction = "DESC"
		}
		switch column {
		case "grid_linked":
			if access.IsAdmin && filter.LinkedIDs != nil {
				usePageIDs = false
				order = "grid_linked " + direction
			}
		case "id", "key", "path", "created_at", "updated_at":
			order = "o." + column + " " + direction
		case "class":
			order = "o.class_key " + direction
		case "published":
			order = "o.published " + direction
		default:
			if !slices.Contains(passwordKeys, column) {
				usePageIDs = false
				order = fmt.Sprintf("o.data->>'%s' %s", column, direction)
			}
		}
	}
	perPage, page := filter.PerPage, filter.Page
	if perPage < 1 {
		perPage = 25
	}
	if perPage > 100 {
		perPage = 100
	}
	if page < 1 {
		page = 1
	}

	offset := int64(page-1) * int64(perPage)
	published := filter.Published != nil && *filter.Published
	var pageIDs []int64
	selectPage := func(visible []int64) error {
		selected, err := queries.StudioMetadataPage(ctx, sqlc.StudioMetadataPageParams{
			SortBy:     strings.ToLower(strings.TrimPrefix(order, "o.")),
			PageOffset: offset, PageSize: int32(perPage), IsAdmin: access.IsAdmin,
			VisibleIds: visible, ClassKey: filter.ClassKey, HasPublished: filter.Published != nil,
			Published: published, ParentPath: filter.ParentPath,
		})
		if err != nil {
			return fmt.Errorf("select studio metadata page: %w", err)
		}
		result.Total = selected.Total
		pageIDs = selected.PageIds
		return nil
	}
	// For inherited rows, searches and restricted listings must still resolve
	// ancestor rights and working data before counting or slicing the result.
	preselect := usePageIDs && access.IsAdmin
	if !preselect {
		var inherited bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (
 SELECT FROM objects o JOIN object_classes c ON c.id=o.class_id
 WHERE o.type='object' AND o.inherit_parent AND ($1::text='' OR c.key=$1)
 )`, filter.ClassKey).Scan(&inherited)
		if err != nil {
			return result, fmt.Errorf("check studio inheritance: %w", err)
		}
		preselect = !inherited
	}
	if preselect {
		pageIDs, result.Total, err = studioPageIDs(ctx, tx, access, filter, order, passwordKeys, perPage, offset)
		if err != nil {
			return result, fmt.Errorf("select studio object page: %w", err)
		}
		usePageIDs = true
	}
	type inheritanceNodeRow struct {
		ID            int64
		ParentID      *int64
		ClassID       int64
		Path          string
		InheritParent bool
	}
	var nodeRows []inheritanceNodeRow
	if preselect || filter.Query != "" || filter.ParentPath != "" {
		candidateIDs := pageIDs
		if !preselect {
			candidateIDs, err = queries.StudioObjectCandidateIDs(ctx, sqlc.StudioObjectCandidateIDsParams{
				ClassKey: filter.ClassKey, HasPublished: filter.Published != nil, Published: published,
				ParentPath: filter.ParentPath, Query: filter.Query,
			})
			if err != nil {
				return result, fmt.Errorf("load studio object candidates: %w", err)
			}
		}
		rows, loadErr := queries.ListStudioInheritanceNodesForIDs(ctx, sqlc.ListStudioInheritanceNodesForIDsParams{
			ObjectIds: candidateIDs,
			ClassKey:  filter.ClassKey,
		})
		if loadErr != nil {
			err = loadErr
		} else {
			for _, row := range rows {
				nodeRows = append(nodeRows, inheritanceNodeRow{ID: row.ID, ParentID: row.ParentID, ClassID: row.ClassID, Path: row.Path, InheritParent: row.InheritParent})
			}
		}
	} else {
		rows, loadErr := queries.ListStudioInheritanceNodes(ctx, filter.ClassKey)
		if loadErr != nil {
			err = loadErr
		} else {
			for _, row := range rows {
				nodeRows = append(nodeRows, inheritanceNodeRow{ID: row.ID, ParentID: row.ParentID, ClassID: row.ClassID, Path: row.Path, InheritParent: row.InheritParent})
			}
		}
	}
	if err != nil {
		return result, fmt.Errorf("load studio object paths: %w", err)
	}
	nodes := make(map[int64]*studioInheritanceNode, len(nodeRows))
	for _, row := range nodeRows {
		node := &studioInheritanceNode{
			id: row.ID, parentID: row.ParentID, classID: row.ClassID, path: row.Path, inherits: row.InheritParent,
		}
		nodes[node.id] = node
	}

	localized := make(map[string][]string)
	visibility := make(map[int64]bool)
	known := make(map[int64]bool)
	visiting := make(map[int64]bool)
	var visible func(*studioInheritanceNode) (bool, error)
	visible = func(node *studioInheritanceNode) (bool, error) {
		if !access.Allows(core.ElementObject, node.path, core.RightView) {
			return false, nil
		}
		if known[node.id] {
			return visibility[node.id], nil
		}
		if visiting[node.id] {
			return false, fmt.Errorf("%w: object inheritance cycle", core.ErrConflict)
		}
		visiting[node.id] = true
		defer delete(visiting, node.id)
		if node.inherits {
			if node.parentID == nil {
				return false, fmt.Errorf("%w: inheritance parent missing", core.ErrConflict)
			}
			parent := nodes[*node.parentID]
			if parent == nil || parent.classID != node.classID {
				return false, fmt.Errorf("%w: invalid inheritance parent", core.ErrConflict)
			}
			allowed, err := visible(parent)
			if err != nil || !allowed {
				known[node.id] = err == nil
				return false, err
			}
			classKey := strconv.FormatInt(node.classID, 10)
			if _, found := localized[classKey]; !found {
				var raw any
				decoder := json.NewDecoder(bytes.NewReader(definitions[node.classID]))
				decoder.UseNumber()
				if err := decoder.Decode(&raw); err != nil {
					return false, fmt.Errorf("decode studio class definition: %w", err)
				}
				definition, err := fields.ParseClassDefinition(raw)
				if err != nil {
					return false, fmt.Errorf("parse studio class definition: %w", err)
				}
				localized[classKey] = []string{}
				for _, field := range definition.Fields {
					if field.Localized {
						localized[classKey] = append(localized[classKey], field.Name)
					}
				}
			}
		}
		known[node.id], visibility[node.id] = true, true
		return true, nil
	}
	allowed := make([]int64, 0, len(nodes))
	for _, node := range nodes {
		ok, err := visible(node)
		if err != nil {
			return result, err
		}
		if ok {
			allowed = append(allowed, node.id)
		}
	}
	if usePageIDs {
		if !preselect {
			if err := selectPage(allowed); err != nil {
				return result, err
			}
		}
		// Load working versions only for the page and the parents needed
		// to resolve it. A parent may contribute data without being a row.
		needed := make(map[int64]bool, len(pageIDs))
		allowed = allowed[:0]
		for _, id := range pageIDs {
			for !needed[id] {
				node := nodes[id]
				if node == nil || !visibility[id] {
					return result, fmt.Errorf("%w: invalid studio page selection", core.ErrConflict)
				}
				needed[id] = true
				allowed = append(allowed, id)
				if !node.inherits {
					break
				}
				id = *node.parentID
			}
		}
		offset = 0
	}
	localizedJSON, err := json.Marshal(localized)
	if err != nil {
		return result, fmt.Errorf("encode studio localized fields: %w", err)
	}
	const inputs = `inputs AS (
		SELECT o.id, o.parent_id, o.class_id, o.key, o.path, c.key AS class_key, o.published,
			o.inherit_parent, COALESCE(v.snapshot, o.data) AS working, o.created_at, o.updated_at
		FROM objects o JOIN object_classes c ON c.id = o.class_id
		LEFT JOIN LATERAL (
			SELECT snapshot FROM versions WHERE element_type = 'object' AND element_id = o.id
			ORDER BY version_number DESC LIMIT 1
		) v ON true
		WHERE o.id = ANY($1::bigint[])
	)`
	invalid, err := queries.HasInvalidStudioInheritanceData(ctx, sqlc.HasInvalidStudioInheritanceDataParams{
		ObjectIds: allowed, LocalizedFields: localizedJSON,
	})
	if err != nil {
		return result, fmt.Errorf("validate studio inheritance data: %w", err)
	}
	if invalid {
		return result, fmt.Errorf("%w: invalid inherited object data", core.ErrConflict)
	}
	const cte = `WITH RECURSIVE ` + inputs + `, resolved AS (
		SELECT id, parent_id, class_id, key, path, class_key, published, working AS data, created_at, updated_at
		FROM inputs WHERE NOT inherit_parent
		UNION ALL
		SELECT child.id, child.parent_id, child.class_id, child.key, child.path, child.class_key, child.published,
			parent.data || child.working || COALESCE((
				SELECT jsonb_object_agg(entry.key,
					CASE WHEN jsonb_typeof(parent.data -> entry.key) = 'object'
						THEN (parent.data -> entry.key) || entry.value ELSE entry.value END)
				FROM jsonb_each(child.working) entry
				WHERE entry.key IN (SELECT jsonb_array_elements_text(COALESCE($2::jsonb -> child.class_id::text, '[]'::jsonb)))
					AND jsonb_typeof(entry.value) = 'object'
			), '{}'::jsonb), child.created_at, child.updated_at
		FROM resolved parent JOIN inputs child ON child.parent_id = parent.id
		WHERE child.inherit_parent AND child.class_id = parent.class_id
	) `
	where := " WHERE true"
	args := []any{allowed, localizedJSON}
	if strings.HasPrefix(order, "grid_linked ") {
		args = append(args, filter.LinkedIDs)
		order = strings.Replace(order, "grid_linked", "(o.id IN (SELECT unnest($3::bigint[])))", 1)
	}
	if filter.Published != nil {
		args = append(args, *filter.Published)
		where += fmt.Sprintf(" AND o.published = $%d", len(args))
	}
	// Password-typed fields hold hashes that the response removes:
	// they must not be searchable or sortable either (an oracle).
	if filter.Query != "" {
		args = append(args, "%"+filter.Query+"%", passwordKeys)
		where += fmt.Sprintf(" AND (o.key ILIKE $%d OR o.path ILIKE $%d OR (o.data - $%d::text[])::text ILIKE $%d)", len(args)-1, len(args)-1, len(args), len(args)-1)
	}
	if filter.ParentPath != "" {
		// Escaped LIKE: stored keys may contain % and _ (non-C
		// collations make range bounds unreliable).
		args = append(args, likeEscape(filter.ParentPath)+"/%")
		where += fmt.Sprintf(" AND o.path LIKE $%d ESCAPE '\\'", len(args))
	}
	if !usePageIDs {
		bind := func(value any) string {
			args = append(args, value)
			return fmt.Sprintf("$%d", len(args))
		}
		if filter.TagID > 0 {
			where += " AND " + gridTagSQL(core.ElementKindObject, "o.id", bind(filter.TagID))
		}
		where += andAll(gridConditionSQL("o.data", filter.Conditions, bind))
	}
	if usePageIDs {
		args = append(args, pageIDs)
		where += fmt.Sprintf(" AND o.id = ANY($%d::bigint[])", len(args))
	}
	// Content filters require effective values before pagination. Count
	// matches in the same pass instead of resolving every version twice.
	countColumn := ""
	if !usePageIDs {
		countColumn = ", count(*) OVER ()"
	}
	args = append(args, perPage, offset)
	rows, err := tx.Query(ctx, cte+`SELECT o.id, o.key, o.path, o.class_key, o.published, o.data, o.created_at, o.updated_at`+countColumn+`
		FROM resolved o`+where+fmt.Sprintf(" ORDER BY %s, o.id ASC LIMIT $%d OFFSET $%d", order, len(args)-1, len(args)), args...)
	if err != nil {
		return result, fmt.Errorf("list studio objects: %w", err)
	}
	result.Items = []core.ObjectSummary{}
	for rows.Next() {
		var item core.ObjectSummary
		dest := []any{&item.ID, &item.Key, &item.Path, &item.ClassKey, &item.Published, &item.Data, &item.CreatedAt, &item.UpdatedAt}
		if !usePageIDs {
			dest = append(dest, &result.Total)
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			return result, fmt.Errorf("scan studio object: %w", err)
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return result, fmt.Errorf("iterate studio objects: %w", err)
	}
	rows.Close()
	// A page beyond the last match has no row carrying the window count.
	if !usePageIDs && offset > 0 && len(result.Items) == 0 {
		if err := tx.QueryRow(ctx, cte+"SELECT count(*) FROM resolved o"+where, args[:len(args)-2]...).Scan(&result.Total); err != nil {
			return result, fmt.Errorf("count studio objects: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("commit studio object listing: %w", err)
	}
	result.Page, result.PerPage = page, perPage
	result.Pages = int((result.Total + int64(perPage) - 1) / int64(perPage))
	return result, nil
}
