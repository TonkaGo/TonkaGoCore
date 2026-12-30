package render

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
)

type brickErrorsFail struct{}

// FailOnBrickError makes a failing brick fail the whole render. Mails use
// it: they must not go out with a part missing.
func FailOnBrickError(ctx context.Context) context.Context {
	return context.WithValue(ctx, brickErrorsFail{}, true)
}

// placedBrick renders one brick and keeps its errors away from the rest of
// the page: visitors see the page without the brick, the editor gets a
// notice in its place.
func (v *DocumentView) placedBrick(id, brickType string, source map[string]any) (template.HTML, error) {
	rendered, err := v.recoveredBrick(id, brickType, source)
	if err == nil {
		return rendered, nil
	}
	// An ended request is no fault of the brick.
	if v.ctx.Value(brickErrorsFail{}) != nil || v.ctx.Err() != nil {
		return "", err
	}
	// The cause may be temporary: the page must not stay in the cache.
	if notify, ok := v.ctx.Value(brickActionObserver{}).(func()); ok {
		notify()
	}
	line := brickErrorLine(err)
	slog.ErrorContext(v.ctx, "brick skipped", "kind", brickType, "line", line, "error", err)
	if !v.editmode {
		return "", nil
	}
	place := ""
	if line > 0 {
		place = fmt.Sprintf(" (render.html, line %d)", line)
	}
	return template.HTML(`<p class="tonkago-brick-error" role="alert">The brick “` + template.HTMLEscapeString(brickType) +
		`” cannot be shown` + place + `. Visitors see the page without it.</p>`), nil
}

// recoveredBrick turns a panic of project code into an error.
func (v *DocumentView) recoveredBrick(id, brickType string, source map[string]any) (rendered template.HTML, err error) {
	defer func() {
		switch cause := recover(); cause {
		case nil:
		case http.ErrAbortHandler:
			panic(cause)
		default:
			rendered, err = "", fmt.Errorf("brick %s: panic: %v", brickType, cause)
		}
	}()
	return v.brickAt(id, brickType, source)
}

var templateErrorLine = regexp.MustCompile(`^template: [^:]*:(\d+)`)

// brickErrorLine is the line of the template that failed, 0 when unknown.
// The text of the error stays out of the page and the log: it can contain
// content.
func brickErrorLine(err error) int {
	for ; err != nil; err = errors.Unwrap(err) {
		if match := templateErrorLine.FindStringSubmatch(err.Error()); match != nil {
			line, _ := strconv.Atoi(match[1])
			return line
		}
	}
	return 0
}
