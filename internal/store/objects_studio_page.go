package store

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/jackc/pgx/v5"
)

// Studio page selection uses the same repeatable-read snapshot as hydration.
// Only rules and the resulting page of IDs cross the database boundary.
// The caller constructs order from validated identifiers and directions.
func studioPageIDs(ctx context.Context, tx pgx.Tx, access core.UserAccess, filter core.ObjectGridFilter, order string, passwords []string, limit int, offset int64) ([]int64, int64, error) {
	var args []any
	bind := func(value any) string {
		args = append(args, value)
		return fmt.Sprintf("$%d", len(args))
	}
	where := []string{"o.type='object'"}
	if filter.ClassKey != "" {
		where = append(where, "c.key="+bind(filter.ClassKey))
	}
	if filter.ParentPath != "" {
		where = append(where, "starts_with(o.path,"+bind(filter.ParentPath+"/")+")")
	}
	if filter.Published != nil {
		where = append(where, "o.published="+bind(*filter.Published))
	}
	if filter.TagID > 0 {
		where = append(where, gridTagSQL(core.ElementKindObject, "o.id", bind(filter.TagID)))
	}
	rules := access.ObjectViewBoundaries()
	var prefixes []string
	for prefix := range rules {
		if prefix != "/" {
			prefixes = append(prefixes, prefix)
		}
	}
	if len(prefixes) == 0 {
		if !rules["/"] {
			return nil, 0, nil
		}
	} else {
		// The first matching boundary already includes the union across roles.
		sort.Slice(prefixes, func(i, j int) bool { return len(prefixes[i]) > len(prefixes[j]) })
		values := make([]bool, len(prefixes))
		for i, prefix := range prefixes {
			values[i] = rules[prefix]
		}
		where = append(where, fmt.Sprintf(`COALESCE((
 SELECT allowed
 FROM unnest(%s::text[], %s::boolean[]) WITH ORDINALITY AS rule(prefix,allowed,pos)
 WHERE o.path = prefix OR starts_with(o.path, prefix || '/')
 ORDER BY pos LIMIT 1
 ), %s)`, bind(prefixes), bind(values), bind(rules["/"])))
	}
	join := ""
	working := "COALESCE(v.snapshot,o.data)"
	if filter.Query != "" || len(filter.Conditions) > 0 || strings.HasPrefix(order, "o.data->>") {
		join = `LEFT JOIN LATERAL (
 SELECT snapshot FROM versions WHERE element_type='object' AND element_id=o.id
 ORDER BY version_number DESC LIMIT 1
 ) v ON true`
	}
	if filter.Query != "" {
		search := bind("%" + filter.Query + "%")
		data := working
		if len(passwords) > 0 {
			data = "(" + working + " - " + bind(passwords) + "::text[])"
		}
		where = append(where, "(o.key ILIKE "+search+" OR o.path ILIKE "+search+" OR "+data+"::text ILIKE "+search+")")
	}
	where = append(where, gridConditionSQL(working, filter.Conditions, bind)...)
	column, direction, _ := strings.Cut(order, " ")
	column = strings.Replace(column, "o.data", working, 1)
	if column == "grid_linked" {
		column = "(o.id IN (SELECT unnest(" + bind(filter.LinkedIDs) + "::bigint[])))"
	}
	if column == "o.class_key" {
		column = "c.key"
	}
	material := "NOT MATERIALIZED"
	if filter.Query != "" || len(prefixes) > 0 {
		material = "MATERIALIZED"
	}
	stmt := fmt.Sprintf(`WITH eligible AS %s (
 SELECT o.id, %s AS sort_value
 FROM objects o JOIN object_classes c ON c.id=o.class_id
 %s
 WHERE %s
 )
 SELECT count(*), ARRAY(
 SELECT id FROM eligible ORDER BY sort_value %s, id ASC LIMIT %s OFFSET %s
 ) FROM eligible`, material, column, join, strings.Join(where, " AND "), direction, bind(limit), bind(offset))
	var ids []int64
	var total int64
	err := tx.QueryRow(ctx, stmt, args...).Scan(&total, &ids)
	return ids, total, err
}
