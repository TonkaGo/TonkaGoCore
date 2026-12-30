package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSessionErrorIgnoresAClientThatLeft(t *testing.T) {
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	canceled := fmt.Errorf("query: %w", context.Canceled)
	for name, tc := range map[string]struct {
		ctx    context.Context
		err    error
		logged bool
	}{
		"client left":                   {gone, canceled, false},
		"database down, client left":    {gone, errors.New("database down"), true},
		"canceled inside, client waits": {t.Context(), canceled, true},
		"database down, client waits":   {t.Context(), errors.New("database down"), true},
	} {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
			answer := httptest.NewRecorder()
			sessionError(answer, httptest.NewRequestWithContext(tc.ctx, http.MethodGet, "/", nil), tc.err)
			if got := output.Len() > 0; got != tc.logged {
				t.Fatalf("logged = %v: %s", got, output.String())
			}
			if got := answer.Code == http.StatusInternalServerError; got != tc.logged {
				t.Fatalf("status = %d", answer.Code)
			}
		})
	}
}
