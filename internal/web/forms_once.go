package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/messages"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
)

// A form page can be sent more than once: a reload after an error page, the
// back button or a second click without JavaScript. Every submission is
// therefore claimed before it is processed. The same content from the same
// form page runs once, other content is a new submission.

const (
	// submissionWait is how long a repeated submission waits for the first one.
	submissionWait = 8 * time.Second
	submissionPoll = 200 * time.Millisecond
)

var errSubmissionPending = errors.New("form submission has no result yet")

type submissionClaim struct {
	limits *store.FormRateLimits
	key    string
}

// submissionParts lists the content that makes a submission unique. The answer
// of the captcha differs with every click and does not count.
func submissionParts(token, brick, captchaField string, values url.Values, files map[string][]*multipart.FileHeader) ([]string, error) {
	parts := []string{token, brick}
	for _, name := range sortedKeys(values) {
		if name == captchaField && name != "" {
			continue
		}
		parts = append(parts, "value", name, strconv.Itoa(len(values[name])))
		parts = append(parts, values[name]...)
	}
	for _, name := range sortedKeys(files) {
		for _, file := range files[name] {
			sum, err := fileSum(file)
			if err != nil {
				return nil, err
			}
			parts = append(parts, "file", name, file.Filename, sum)
		}
	}
	return parts, nil
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func fileSum(header *multipart.FileHeader) (string, error) {
	file, err := header.Open()
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// claim reserves the submission. It reports false when the same one is running
// or has run already.
func (c submissionClaim) claim(ctx context.Context) (bool, error) {
	first, _, err := c.limits.Consume(ctx, c.key, 1, int32(service.FormTokenLifetime().Seconds()))
	return first, err
}

// release allows the same content again: nothing was processed.
func (c submissionClaim) release(ctx context.Context) {
	if err := c.limits.Release(context.WithoutCancel(ctx), c.key); err != nil {
		slog.ErrorContext(ctx, "form submission not released", "error", err)
	}
}

// finish stores the result for repeated submissions. The visitor may have left
// by now, the result counts all the same.
func (c submissionClaim) finish(ctx context.Context, succeeded bool) {
	key := c.failedKey()
	if succeeded {
		key = c.doneKey()
	}
	if err := c.limits.Block(context.WithoutCancel(ctx), key, time.Now().Add(service.FormTokenLifetime())); err != nil {
		slog.ErrorContext(ctx, "result of the form submission not stored", "error", err)
	}
}

func (c submissionClaim) doneKey() string   { return c.key + ":done" }
func (c submissionClaim) failedKey() string { return c.key + ":failed" }

// result waits for the first submission and tells whether it succeeded.
func (c submissionClaim) result(ctx context.Context, wait time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		marks, err := c.limits.Blocked(ctx, []string{c.doneKey(), c.failedKey()})
		if err != nil {
			return false, errors.Join(errSubmissionPending, err)
		}
		if _, ok := marks[c.doneKey()]; ok {
			return true, nil
		}
		if _, ok := marks[c.failedKey()]; ok {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, errSubmissionPending
		case <-time.After(submissionPoll):
		}
	}
}

// answerRepeated answers a submission that ran before without running it again.
func (s *SiteRenderer) answerRepeated(w http.ResponseWriter, r *http.Request, claim submissionClaim, document *core.Document, brickID string) {
	succeeded, err := claim.result(r.Context(), submissionWait)
	if err != nil && !errors.Is(err, errSubmissionPending) {
		slog.ErrorContext(r.Context(), "form submission state unreadable", "error", err)
	}
	if !succeeded {
		http.Error(w, messages.Localize(r.Header.Get("Accept-Language"), "This form was sent before without a confirmation. An action may already have been executed. Open the page again to send a new form."), http.StatusConflict)
		return
	}
	message := messages.Localize(document.Language, "This form has already been sent.")
	if brickID != "" {
		message = brickFlash(brickID, message)
	}
	s.setFlashCookie(w, message, time.Now())
	http.Redirect(w, r, r.URL.EscapedPath(), http.StatusSeeOther)
}
