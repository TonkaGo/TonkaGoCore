// Package site defines project-provided page controllers.
package site

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
)

// PageRequest describes a page render. Preview requests must not modify data.
type PageRequest struct {
	DocumentID int64
	Path       string
	Language   string
	Preview    bool
	Query      url.Values
	Objects    ObjectReader
	// Editables holds the decoded editable data of the rendered
	// document by name (JSON numbers preserved; areas included as
	// their decoded maps).
	Editables map[string]any
	// Bricks lists the placed area bricks in order (area, id, type
	// and decoded data incl. settings) for custom logic such as
	// redirects based on configured brick values.
	Bricks []BrickInstance
}

// BrickInstance is one placed area brick of the rendered document.
type BrickInstance struct {
	ID   string
	Type string
	Area string
	Data map[string]any
}

// Editable returns the decoded data of one editable by name.
func (r PageRequest) Editable(name string) (any, bool) {
	value, ok := r.Editables[name]
	return value, ok
}

// Brick returns the placed brick with the given id.
func (r PageRequest) Brick(id string) (BrickInstance, bool) {
	for _, brick := range r.Bricks {
		if brick.ID == id {
			return brick, true
		}
	}
	return BrickInstance{}, false
}

// PageController provides values under .Controller in the page template.
// It must only read data, including during preview.
type PageController func(context.Context, PageRequest) (map[string]any, error)

// FormRequest is supplied only after the public POST protections succeed.
type FormRequest struct {
	DocumentID  int64
	Path        string
	RequestPath string
	Language    string
	Values      url.Values
	Objects     FormObjects
	Email       EmailSender
	Newsletter  NewsletterSubscriber
	// Editables and Bricks carry the page's configured values (see
	// PageRequest) so form logic can branch on them.
	Editables map[string]any
	Bricks    []BrickInstance
}

// Editable returns the decoded data of one editable by name.
func (r FormRequest) Editable(name string) (any, bool) {
	value, ok := r.Editables[name]
	return value, ok
}

// Brick returns the placed brick with the given id.
func (r FormRequest) Brick(id string) (BrickInstance, bool) {
	for _, brick := range r.Bricks {
		if brick.ID == id {
			return brick, true
		}
	}
	return BrickInstance{}, false
}

// FormResult either returns field errors for redisplay or a local redirect.
// Flash stores a short success message; the host signs it into a cookie
// and the next page render shows it under .Form.Flash (then clears it).
type FormResult struct {
	Errors   map[string]string
	Redirect string
	Flash    string
}

type FormController func(context.Context, FormRequest) (FormResult, error)

type Registration struct {
	Template   string
	Controller PageController
	Form       FormController
}

// Registry is an immutable mapping from page templates to controllers.
type Registry struct {
	controllers map[string]PageController
	forms       map[string]FormController
}

func NewRegistry(registrations []Registration) (*Registry, error) {
	controllers := make(map[string]PageController, len(registrations))
	forms := make(map[string]FormController)
	for _, entry := range registrations {
		if !strings.HasPrefix(entry.Template, "site/pages/") ||
			path.Clean(entry.Template) != entry.Template ||
			!strings.HasSuffix(entry.Template, ".html") || entry.Controller == nil {
			return nil, fmt.Errorf("invalid page controller registration for %q", entry.Template)
		}
		if _, exists := controllers[entry.Template]; exists {
			return nil, fmt.Errorf("duplicate page controller registration for %q", entry.Template)
		}
		controllers[entry.Template] = entry.Controller
		if entry.Form != nil {
			forms[entry.Template] = entry.Form
		}
	}
	return &Registry{controllers: controllers, forms: forms}, nil
}

func (r *Registry) HasControllers() bool {
	return r != nil && len(r.controllers) > 0
}

func (r *Registry) HasForm(template string) bool {
	return r != nil && r.forms[template] != nil
}

func (r *Registry) HasForms() bool {
	return r != nil && len(r.forms) > 0
}

func (r *Registry) ExecuteForm(ctx context.Context, template string, request FormRequest) (FormResult, error) {
	if !r.HasForm(template) {
		return FormResult{}, fmt.Errorf("no form controller for %s", template)
	}
	result, err := r.forms[template](ctx, request)
	if err != nil {
		return FormResult{}, fmt.Errorf("form controller %s: %w", template, err)
	}
	return result, nil
}

func (r *Registry) Execute(ctx context.Context, template string, request PageRequest) (map[string]any, error) {
	if r == nil {
		return nil, nil
	}
	controller := r.controllers[template]
	if controller == nil {
		return nil, nil
	}
	result, err := controller(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("page controller %s: %w", template, err)
	}
	return result, nil
}
