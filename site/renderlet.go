package site

import (
	"context"
	"fmt"
	"html/template"
	"regexp"
)

var renderletNamePattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

type RenderletRequest struct {
	Page    PageRequest
	Options map[string]any
}

type RenderletController func(context.Context, RenderletRequest) (template.HTML, error)

type RenderletRegistration struct {
	Name       string
	Controller RenderletController
}

type RenderletRegistry struct {
	controllers map[string]RenderletController
}

func (r *RenderletRegistry) HasControllers() bool {
	return r != nil && len(r.controllers) > 0
}

func NewRenderletRegistry(registrations []RenderletRegistration) (*RenderletRegistry, error) {
	controllers := make(map[string]RenderletController, len(registrations))
	for _, registration := range registrations {
		if !renderletNamePattern.MatchString(registration.Name) || registration.Controller == nil {
			return nil, fmt.Errorf("invalid renderlet registration %q", registration.Name)
		}
		if _, exists := controllers[registration.Name]; exists {
			return nil, fmt.Errorf("duplicate renderlet registration %q", registration.Name)
		}
		controllers[registration.Name] = registration.Controller
	}
	return &RenderletRegistry{controllers: controllers}, nil
}

func (r *RenderletRegistry) Execute(ctx context.Context, name string, request RenderletRequest) (template.HTML, error) {
	if r == nil || r.controllers[name] == nil {
		return "", fmt.Errorf("renderlet %q is not registered", name)
	}
	result, err := r.controllers[name](ctx, request)
	if err != nil {
		return "", fmt.Errorf("renderlet %q: %w", name, err)
	}
	return result, nil
}
