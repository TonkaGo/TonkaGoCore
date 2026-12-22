package service

// Named routes: validation, a short-lived in-memory cache of the
// compiled patterns (the public router asks on every request) and the
// two directions — match an incoming path, build a link by name.

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/staticroute"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

var staticRouteName = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,63}$`)
var staticRouteView = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*\.html$`)
var staticRouteController = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)

const staticRouteCacheTTL = 15 * time.Second

type compiledRoute struct {
	route   store.StaticRoute
	pattern *staticroute.Pattern
}

// StaticRoutesService manages the routes.
type StaticRoutesService struct {
	store        *store.StaticRoutes
	documentPath func(context.Context, int64) (string, error)

	mu      sync.Mutex
	cached  []compiledRoute
	expires time.Time
}

func NewStaticRoutesService(routes *store.StaticRoutes) *StaticRoutesService {
	return &StaticRoutesService{store: routes}
}

// SetDocumentLookup wires the check that a target document exists.
func (s *StaticRoutesService) SetDocumentLookup(lookup func(context.Context, int64) (string, error)) {
	s.documentPath = lookup
}

func (s *StaticRoutesService) invalidate() {
	s.mu.Lock()
	s.expires = time.Time{}
	s.mu.Unlock()
}

// List returns every route for the admin.
func (s *StaticRoutesService) List(ctx context.Context) ([]store.StaticRoute, error) {
	return s.store.List(ctx)
}

func (s *StaticRoutesService) validate(ctx context.Context, id int64, input *store.StaticRouteInput) error {
	if !staticRouteName.MatchString(input.Name) {
		return fmt.Errorf("%w: Name nur aus a-z, 0-9, _ . - (max. 64 Zeichen)", core.ErrInvalid)
	}
	if _, err := staticroute.New(input.Pattern, input.Variables, input.Reverse); err != nil {
		return fmt.Errorf("%w: %v", core.ErrInvalid, err)
	}
	if input.DocumentID != nil && *input.DocumentID < 1 {
		input.DocumentID = nil
	}
	if input.DocumentID != nil {
		// A document target brings its own template and controller.
		input.Controller, input.View = "", ""
		if s.documentPath != nil {
			if _, err := s.documentPath(ctx, *input.DocumentID); err != nil {
				return fmt.Errorf("%w: Zielseite existiert nicht", core.ErrInvalid)
			}
		}
	} else {
		if input.Controller == "" && input.View == "" {
			return fmt.Errorf("%w: Zielseite oder Controller/View angeben", core.ErrInvalid)
		}
		if input.Controller != "" && !staticRouteController.MatchString(input.Controller) {
			return fmt.Errorf("%w: ungültiger Controller-Schlüssel", core.ErrInvalid)
		}
		if input.View != "" && (!staticRouteView.MatchString(input.View) || strings.Contains(input.View, "..")) {
			return fmt.Errorf("%w: View muss ein relativer .html-Pfad sein (z. B. site/shop/product.html)", core.ErrInvalid)
		}
	}
	if input.Priority == 0 {
		input.Priority = 1
	}
	existing, err := s.store.FindByName(ctx, input.SiteID, input.Name)
	if err != nil {
		return err
	}
	if existing != nil && existing.ID != id {
		return fmt.Errorf("%w: Der Name %q existiert bereits", core.ErrConflict, input.Name)
	}
	return nil
}

func (s *StaticRoutesService) Create(ctx context.Context, input store.StaticRouteInput) (*store.StaticRoute, error) {
	if err := s.validate(ctx, 0, &input); err != nil {
		return nil, err
	}
	route, err := s.store.Create(ctx, input)
	s.invalidate()
	return route, err
}

func (s *StaticRoutesService) Update(ctx context.Context, id int64, input store.StaticRouteInput) (*store.StaticRoute, error) {
	if err := s.validate(ctx, id, &input); err != nil {
		return nil, err
	}
	route, err := s.store.Update(ctx, id, input)
	s.invalidate()
	return route, err
}

func (s *StaticRoutesService) Delete(ctx context.Context, id int64) error {
	err := s.store.Delete(ctx, id)
	s.invalidate()
	return err
}

// compiled returns the routes ordered for matching: higher priority
// first, a site's own routes before global ones, then the older one.
func (s *StaticRoutesService) compiled(ctx context.Context) ([]compiledRoute, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.expires) {
		return s.cached, nil
	}
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]compiledRoute, 0, len(rows))
	for _, row := range rows {
		if pattern, err := staticroute.New(row.Pattern, row.Variables, row.Reverse); err == nil {
			list = append(list, compiledRoute{route: row, pattern: pattern})
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i].route, list[j].route
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		if (a.SiteID != nil) != (b.SiteID != nil) {
			return a.SiteID != nil
		}
		return a.ID < b.ID
	})
	s.cached, s.expires = list, time.Now().Add(staticRouteCacheTTL)
	return list, nil
}

func routeAppliesTo(route store.StaticRoute, siteID *int64) bool {
	return route.SiteID == nil || (siteID != nil && *route.SiteID == *siteID)
}

// Match finds the route for a request path of a site and returns its
// placeholder values.
func (s *StaticRoutesService) Match(ctx context.Context, siteID *int64, path string) (*store.StaticRoute, map[string]string, error) {
	list, err := s.compiled(ctx)
	if err != nil {
		return nil, nil, err
	}
	for index := range list {
		if !routeAppliesTo(list[index].route, siteID) {
			continue
		}
		if values, ok := list[index].pattern.Match(path); ok {
			route := list[index].route
			return &route, values, nil
		}
	}
	return nil, nil, nil
}

// Build creates the path of a named route: the site's own route wins
// over a global one of the same name.
func (s *StaticRoutesService) Build(ctx context.Context, siteID *int64, name string, values map[string]string) (string, error) {
	list, err := s.compiled(ctx)
	if err != nil {
		return "", err
	}
	var chosen *compiledRoute
	for index := range list {
		item := &list[index]
		if item.route.Name != name || !routeAppliesTo(item.route, siteID) {
			continue
		}
		if chosen == nil || (item.route.SiteID != nil && chosen.route.SiteID == nil) {
			chosen = item
		}
	}
	if chosen == nil {
		return "", fmt.Errorf("route %q is not defined", name)
	}
	return chosen.pattern.Build(values)
}
