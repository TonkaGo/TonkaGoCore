package store

// Named routes (pattern → document), see migration 0077.

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// StaticRoute is one named route; DocumentPath is the target's path.
type StaticRoute struct {
	ID      int64
	SiteID  *int64
	Name    string
	Pattern string
	// Variables (comma separated) switch the pattern to a regular
	// expression whose groups they name; Reverse builds links.
	Variables string
	Reverse   string
	// DocumentID is nil for routes that render a controller/view
	// without a document.
	DocumentID   *int64
	DocumentPath string
	Controller   string
	View         string
	Priority     int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// StaticRouteInput is the writable part.
type StaticRouteInput struct {
	SiteID     *int64
	Name       string
	Pattern    string
	Variables  string
	Reverse    string
	DocumentID *int64
	Controller string
	View       string
	Priority   int
}

type StaticRoutes struct {
	pool *pgxpool.Pool
}

func NewStaticRoutes(pool *pgxpool.Pool) *StaticRoutes { return &StaticRoutes{pool: pool} }

const staticRouteSelect = `SELECT r.id, r.site_id, r.name, r.pattern, r.variables, r.reverse, r.document_id, COALESCE(d.path, ''), r.controller, r.view, r.priority, r.created_at, r.updated_at
FROM static_routes r LEFT JOIN documents d ON d.id = r.document_id`

func scanStaticRoute(row pgx.Row) (StaticRoute, error) {
	var route StaticRoute
	err := row.Scan(&route.ID, &route.SiteID, &route.Name, &route.Pattern, &route.Variables, &route.Reverse, &route.DocumentID, &route.DocumentPath, &route.Controller, &route.View, &route.Priority, &route.CreatedAt, &route.UpdatedAt)
	return route, err
}

// List returns every route (global first, then by name).
func (s *StaticRoutes) List(ctx context.Context) ([]StaticRoute, error) {
	rows, err := s.pool.Query(ctx, staticRouteSelect+` ORDER BY r.site_id NULLS FIRST, r.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	routes := []StaticRoute{}
	for rows.Next() {
		route, err := scanStaticRoute(rows)
		if err != nil {
			return nil, err
		}
		routes = append(routes, route)
	}
	return routes, rows.Err()
}

// Get returns one route (core.ErrNotFound when missing).
func (s *StaticRoutes) Get(ctx context.Context, id int64) (*StaticRoute, error) {
	route, err := scanStaticRoute(s.pool.QueryRow(ctx, staticRouteSelect+` WHERE r.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &route, nil
}

// FindByName returns the route with exactly this site scope and name
// (nil when none).
func (s *StaticRoutes) FindByName(ctx context.Context, siteID *int64, name string) (*StaticRoute, error) {
	route, err := scanStaticRoute(s.pool.QueryRow(ctx, staticRouteSelect+` WHERE COALESCE(r.site_id, 0) = COALESCE($1::bigint, 0) AND r.name = $2`, siteID, name))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &route, nil
}

func (s *StaticRoutes) Create(ctx context.Context, input StaticRouteInput) (*StaticRoute, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO static_routes (site_id, name, pattern, variables, reverse, document_id, controller, view, priority) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		input.SiteID, input.Name, input.Pattern, input.Variables, input.Reverse, input.DocumentID, input.Controller, input.View, input.Priority).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

func (s *StaticRoutes) Update(ctx context.Context, id int64, input StaticRouteInput) (*StaticRoute, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE static_routes SET site_id = $2, name = $3, pattern = $4, variables = $5, reverse = $6, document_id = $7, controller = $8, view = $9, priority = $10, updated_at = now() WHERE id = $1`,
		id, input.SiteID, input.Name, input.Pattern, input.Variables, input.Reverse, input.DocumentID, input.Controller, input.View, input.Priority)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, core.ErrNotFound
	}
	return s.Get(ctx, id)
}

func (s *StaticRoutes) Delete(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM static_routes WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return core.ErrNotFound
	}
	return nil
}
