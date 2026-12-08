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
