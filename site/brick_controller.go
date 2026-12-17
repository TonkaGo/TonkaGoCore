package site

import (
	"context"
	"fmt"
	"regexp"
)

// BrickController is the Go logic of one brick type, the brick
// counterpart of a page controller:
//
//   - Action runs before the brick template (GET); its values arrive
//     there as .Action (same as WithBrickAction).
//   - Submit handles a form posted from inside the brick (POST). The
//     host runs the same protection as for page forms first (CSRF
//     token, rate limit, body limits) and identifies the brick by the
//     hidden field _brick that {{ .Form.Hidden }} prints.
//
// Either may be nil. Register it with tonkago.WithBrickController or
// ship it in a bundle (bundle.BrickControllerProvider).
//
//	tonkago.WithBrickController("newsletter-signup", site.BrickController{
//	    Submit: func(c *site.BrickFormContext) error {
//	        if c.Field("email") == "" {
//	            c.Fail("email", "Bitte eine E-Mail-Adresse angeben.")
//	            return nil
//	        }
//	        c.Flash("Danke!")
//	        return nil
//	    },
//	})
type BrickController struct {
	Action BrickAction
	Submit BrickSubmit
}

// BrickSubmit handles the form of one brick.
type BrickSubmit func(c *BrickFormContext) error

// BrickFormContext is the POST context of a brick form: everything of
// a page form (Field, Fail, Flash, RedirectTo, Handle, Objects, Email,
// Newsletter, …) plus the submitting brick with its stored values.
type BrickFormContext struct {
	*FormContext
	Brick BrickInstance
}

// Setting returns the plain value of a field or setting of the
// submitting brick (configured in the studio, not by the visitor).
func (c *BrickFormContext) Setting(name string) string {
	return editableText(c.Brick.Data[name])
}

// SettingElement returns the element a brick "element" setting points
// to ({"type":"document","id":12}); ok is false when unset.
func (c *BrickFormContext) SettingElement(name string) (kind string, id int64, ok bool) {
	value, present := c.Brick.Data[name].(map[string]any)
	if !present {
		return "", 0, false
	}
	kind, _ = value["type"].(string)
	switch typed := value["id"].(type) {
	case float64:
		id = int64(typed)
	case int64:
		id = typed
	case int:
		id = int64(typed)
	case interface{ Int64() (int64, error) }:
		id, _ = typed.Int64()
	}
	return kind, id, kind != "" && id > 0
}

var brickIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ValidBrickID reports whether a submitted _brick value has the shape
// of a brick id (the host still looks it up on the page).
func ValidBrickID(id string) bool { return brickIDPattern.MatchString(id) }

// RunBrickSubmit runs a brick form handler (used by the host).
func RunBrickSubmit(ctx context.Context, request DocumentFormRequest, brick BrickInstance, submit BrickSubmit) (FormResult, error) {
	if submit == nil {
		return FormResult{}, fmt.Errorf("brick %s has no submit handler", brick.Type)
	}
	form := NewFormContext(ctx, request)
	err := submit(&BrickFormContext{FormContext: form, Brick: brick})
	return form.Result(), err
}
