package site

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

// Controller is the optional base of an action controller (a marker:
// controllers stay stateless, everything per request arrives in the
// Context, so one value serves concurrent renders).
type Controller struct{}

// ViewNamer lets a controller override the conventional view of an
// action (site/documents/<action>.html).
type ViewNamer interface {
	ViewFor(action string) string
}

// Actions turns action controllers into registrations: a controller is
// a named struct, every exported method with an action signature is one
// action. Pages without logic need no action at all — a document
// renders its template without a controller.
//
//	page action:  func (T) Name(c *site.Context) error
//	form action:  func (T) NameSubmit(c *site.FormContext) error   (POST of Name)
//
// Key "<controller>.<action>" (kebab-case: "EditablesTest" →
// "editables-test"), view site/documents/<action>.html unless the
// controller implements ViewNamer or the action calls RenderView.
//
// The previous signatures stay accepted:
//
//	func (T) Name(ctx context.Context, r site.DocumentRequest) (map[string]any, error)
//	func (T) NameForm(ctx context.Context, r site.DocumentFormRequest) (site.FormResult, error)
func Actions(controllers ...any) ([]Registration, error) {
	registrations := make([]Registration, 0, len(controllers))
	for _, controller := range controllers {
		own, err := actionsOfController(controller)
		if err != nil {
			return nil, err
		}
		registrations = append(registrations, own...)
	}
	return registrations, nil
}

// MustActions is Actions for main(): it panics on a malformed
// controller (a programming error caught at startup).
func MustActions(controllers ...any) []Registration {
	registrations, err := Actions(controllers...)
	if err != nil {
		panic(err)
	}
	return registrations
}

func actionsOfController(controller any) ([]Registration, error) {
	typ := reflect.TypeOf(controller)
	for typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ == nil || typ.Kind() != reflect.Struct || typ.Name() == "" {
		return nil, fmt.Errorf("site: controller needs a named struct type, got %T", controller)
	}
	base := kebabCase(typ.Name())

	// Pointer value: value- and pointer-receiver methods are both in
	// the method set.
	pointer := reflect.New(typ)
	value := reflect.ValueOf(controller)
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	pointer.Elem().Set(value)

	page, form, order, err := collectActions(pointer)
	if err != nil {
		return nil, fmt.Errorf("site: controller %s: %w", typ.Name(), err)
	}
	if len(page) == 0 {
		return nil, fmt.Errorf("site: controller %s has no actions", typ.Name())
	}
	for action := range form {
		if _, ok := page[action]; !ok {
			return nil, fmt.Errorf("site: controller %s: form action for unknown action %q", typ.Name(), action)
		}
	}
	viewNamer, _ := pointer.Interface().(ViewNamer)
	registrations := make([]Registration, 0, len(order))
	for _, action := range order {
		view := "site/documents/" + action + ".html"
		if viewNamer != nil {
			if custom := strings.TrimSpace(viewNamer.ViewFor(action)); custom != "" {
				view = custom
			}
		}
		registrations = append(registrations, Registration{
			Key:        base + "." + action,
			Template:   view,
			Controller: page[action],
			Form:       form[action],
		})
	}
	return registrations, nil
}

var (
	contextType     = reflect.TypeOf((*Context)(nil))
	formContextType = reflect.TypeOf((*FormContext)(nil))
	stdContextType  = reflect.TypeOf((*context.Context)(nil)).Elem()
	requestType     = reflect.TypeOf(DocumentRequest{})
	formRequestType = reflect.TypeOf(DocumentFormRequest{})
	valuesType      = reflect.TypeOf(map[string]any{})
	formResultType  = reflect.TypeOf(FormResult{})
	errorType       = reflect.TypeOf((*error)(nil)).Elem()
)

// collectActions sorts the methods into page and form actions.
func collectActions(pointer reflect.Value) (map[string]DocumentController, map[string]DocumentFormController, []string, error) {
	typ := pointer.Type()
	page := map[string]DocumentController{}
	form := map[string]DocumentFormController{}
	order := []string{}
	for i := 0; i < typ.NumMethod(); i++ {
		method := typ.Method(i)
		signature := method.Type
		bound := pointer.Method(i)
		name := method.Name
		switch {
		// func (T) Name(c *site.Context) error
		case signature.NumIn() == 2 && signature.In(1) == contextType && signature.NumOut() == 1 && signature.Out(0) == errorType:
			page[kebabCase(name)] = func(ctx context.Context, request DocumentRequest) (map[string]any, error) {
				c := NewContext(ctx, request)
				out := bound.Call([]reflect.Value{reflect.ValueOf(c)})
				err, _ := out[0].Interface().(error)
				return c.Vars(), err
			}
			order = append(order, kebabCase(name))
		// func (T) NameSubmit(c *site.FormContext) error
		case signature.NumIn() == 2 && signature.In(1) == formContextType && signature.NumOut() == 1 && signature.Out(0) == errorType:
			action, ok := formActionName(name)
			if !ok {
				return nil, nil, nil, fmt.Errorf("form action %s must end in Submit (e.g. ContactSubmit)", name)
			}
			form[action] = func(ctx context.Context, request DocumentFormRequest) (FormResult, error) {
				c := NewFormContext(ctx, request)
				out := bound.Call([]reflect.Value{reflect.ValueOf(c)})
				err, _ := out[0].Interface().(error)
				return c.Result(), err
			}
		// legacy: func (T) Name(ctx, site.DocumentRequest) (map[string]any, error)
		case signature.NumIn() == 3 && signature.In(1) == stdContextType && signature.In(2) == requestType &&
			signature.NumOut() == 2 && signature.Out(0) == valuesType && signature.Out(1) == errorType:
			page[kebabCase(name)] = func(ctx context.Context, request DocumentRequest) (map[string]any, error) {
				out := bound.Call([]reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(request)})
				values, _ := out[0].Interface().(map[string]any)
				err, _ := out[1].Interface().(error)
				return values, err
			}
			order = append(order, kebabCase(name))
		// legacy: func (T) NameForm(ctx, site.DocumentFormRequest) (site.FormResult, error)
		case signature.NumIn() == 3 && signature.In(1) == stdContextType && signature.In(2) == formRequestType &&
			signature.NumOut() == 2 && signature.Out(0) == formResultType && signature.Out(1) == errorType:
			action, ok := formActionName(name)
			if !ok {
				return nil, nil, nil, fmt.Errorf("form action %s must end in Submit or Form", name)
			}
			form[action] = func(ctx context.Context, request DocumentFormRequest) (FormResult, error) {
				out := bound.Call([]reflect.Value{reflect.ValueOf(ctx), reflect.ValueOf(request)})
				result, _ := out[0].Interface().(FormResult)
				err, _ := out[1].Interface().(error)
				return result, err
			}
		}
	}
	return page, form, order, nil
}

func formActionName(method string) (string, bool) {
	for _, suffix := range []string{"Submit", "Form"} {
		if strings.HasSuffix(method, suffix) && len(method) > len(suffix) {
			return kebabCase(strings.TrimSuffix(method, suffix)), true
		}
	}
	return "", false
}

// kebabCase turns a Go name into its key/view name ("EditablesTest" →
// "editables-test", "HTMLPage" → "html-page").
func kebabCase(name string) string {
	runes := []rune(name)
	var out strings.Builder
	for i, r := range runes {
		if unicode.IsUpper(r) {
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			prevLower := i > 0 && unicode.IsLower(runes[i-1])
			if i > 0 && (prevLower || nextLower) {
				out.WriteRune('-')
			}
			out.WriteRune(unicode.ToLower(r))
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}
