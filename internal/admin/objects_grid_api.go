package admin

// GET /objects/grid: the studio object grid (editor-style table of
// objects with search, order and pagination — unpublished included).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// truncateRunes bounds a free-text filter to max characters.
func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func apiObjectGrid(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		filter := core.ObjectGridFilter{
			ClassKey: query.Get("class"),
			Query:    truncateRunes(query.Get("q"), 200),
			Order:    query.Get("order"),
		}
		if raw := query.Get("parent"); raw != "" {
			parentID, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || parentID < 1 {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid parent.", nil)
				return
			}
			filter.ParentID = parentID
		}
		if raw := query.Get("tag"); raw != "" {
			tagID, err := parseIDString(raw)
			if err != nil {
				respondError(w, r, core.ErrInvalid)
				return
			}
			filter.TagID = tagID
		}
		if raw := query.Get("conditions"); raw != "" {
			if len(raw) > 8<<10 || json.Unmarshal([]byte(raw), &filter.Conditions) != nil {
				respondError(w, r, fmt.Errorf("%w: Invalid filter", core.ErrInvalid))
				return
			}
		}
		if raw := query.Get("published"); raw != "" {
			published, err := strconv.ParseBool(raw)
			if err != nil {
				writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid published.", nil)
				return
			}
			filter.Published = &published
		}
		if raw := query.Get("page"); raw != "" {
			if page, err := strconv.Atoi(raw); err == nil && page > 0 {
				filter.Page = page
			}
		}
		if raw := query.Get("per_page"); raw != "" {
			if perPage, err := strconv.Atoi(raw); err == nil && perPage > 0 {
				filter.PerPage = perPage
			}
		}
		page, err := state.Objects.GridForStudio(r.Context(), access, filter)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(page.Items))
		for _, item := range page.Items {
			rows = append(rows, map[string]any{
				"id":           item.ID,
				"key":          item.Key,
				"path":         item.Path,
				"class":        item.ClassKey,
				"grid_linked":  item.Linked,
				"published":    item.Published,
				"data":         item.Data,
				"created_at":   item.CreatedAt,
				"updated_at":   item.UpdatedAt,
				"completeness": item.Completeness,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":    rows,
			"page":     page.Page,
			"per_page": page.PerPage,
			"total":    page.Total,
			"pages":    page.Pages,
		})
	}
}
