package web

import (
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// brickFlashPrefix marks a flash message that belongs to one brick
// form (site.BrickController.Submit): only that brick shows it.
const brickFlashPrefix = "\x1fbrick:"

func brickFlash(id, message string) string {
	return brickFlashPrefix + id + "\x1f" + message
}

func splitBrickFlash(value string) (id, message string, ok bool) {
	if !strings.HasPrefix(value, brickFlashPrefix) {
		return "", "", false
	}
	id, message, found := strings.Cut(value[len(brickFlashPrefix):], "\x1f")
	if !found || !site.ValidBrickID(id) {
		return "", "", false
	}
	return id, message, true
}

// brickForms lists the placed bricks of a page whose type has a submit
// handler, keyed by brick id.
func (s *SiteRenderer) brickForms(editables []core.DocumentEditable) map[string]site.BrickInstance {
	if len(s.State.BrickSubmits) == 0 {
		return nil
	}
	_, bricks := service.ControllerEditableData(editables)
	forms := map[string]site.BrickInstance{}
	for _, brick := range bricks {
		if _, ok := s.State.BrickSubmits[brick.Type]; ok && site.ValidBrickID(brick.ID) {
			forms[brick.ID] = brick
		}
	}
	return forms
}

// brickFormState hands the page form to the bricks (.Form in bricks).
func brickFormState(form *formView) render.BrickFormState {
	if form == nil {
		return render.BrickFormState{}
	}
	return render.BrickFormState{
		Token: form.Token, Preview: form.Preview, Brick: form.Brick,
		Values: form.Values, Errors: form.Errors, Flash: form.BrickFlash, FlashBrick: form.FlashBrick,
		View: form,
	}
}
