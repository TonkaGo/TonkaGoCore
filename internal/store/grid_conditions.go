package store

import (
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// gridConditionSQL turns the checked conditions of a grid filter into SQL
// over the given jsonb expression. Field names, languages and values are
// always parameters; only the fixed fragments below reach the statement.
func gridConditionSQL(data string, conditions []core.GridCondition, bind func(any) string) []string {
	where := make([]string, 0, len(conditions))
	for _, condition := range conditions {
		node := "(" + data + " -> " + bind(condition.Field) + "::text)"
		if condition.Language != "" {
			node = "(" + node + " -> " + bind(condition.Language) + "::text)"
		}
		text := "(" + node + " #>> '{}')"
		if condition.Op == core.GridOpEmpty || condition.Op == core.GridOpNotEmpty {
			empty := "COALESCE(btrim(" + text + "), '') IN ('', '[]', '{}')"
			if condition.Op == core.GridOpNotEmpty {
				empty = "NOT " + empty
			}
			where = append(where, "("+empty+")")
			continue
		}
		value := bind(condition.Value)
		switch condition.Kind {
		case core.GridKindNumber:
			// CASE keeps text that sits in a number field away from the cast.
			number := "CASE WHEN jsonb_typeof(" + node + ") = 'number' THEN " + text + "::numeric END"
			where = append(where, "("+number+" "+gridComparison(condition.Op)+" "+value+"::text::numeric)")
		case core.GridKindBool:
			where = append(where, "((COALESCE("+text+", '') = 'true') = ("+value+"::text = 'true'))")
		case core.GridKindList:
			where = append(where, "(COALESCE("+node+" @> to_jsonb("+value+"::text), false))")
		case core.GridKindDate:
			// A date without a time covers its whole day.
			day := "left(" + text + ", length(" + value + "::text)) COLLATE \"C\""
			where = append(where, "("+text+" <> '' AND "+day+" "+gridComparison(condition.Op)+" "+value+"::text)")
		default:
			if condition.Op == core.GridOpContains {
				where = append(where, "(strpos(lower("+text+"), lower("+value+"::text)) > 0)")
			} else {
				where = append(where, "("+text+" "+gridComparison(condition.Op)+" "+value+"::text)")
			}
		}
	}
	return where
}

func gridComparison(op string) string {
	switch op {
	case core.GridOpMin:
		return ">="
	case core.GridOpMax:
		return "<="
	case core.GridOpNotEquals:
		return "IS DISTINCT FROM"
	default:
		return "="
	}
}

// gridTagSQL keeps the elements that carry one tag.
func gridTagSQL(kind, id string, tag string) string {
	return fmt.Sprintf("EXISTS (SELECT FROM element_tags et WHERE et.element_kind = '%s' AND et.element_id = %s AND et.tag_id = %s)", kind, id, tag)
}

func andAll(where []string) string {
	if len(where) == 0 {
		return ""
	}
	return " AND " + strings.Join(where, " AND ")
}
