package service

import (
	"context"

	"github.com/tonkago/tonkago/internal/hooks"
)

// hookRunner runs lifecycle hooks around element mutations (wired
// after construction; every call site is nil-safe). Before hooks may
// veto the mutation, after hooks only observe (ARCHITECTURE.md
// §Erweiterbarkeit).
type hookRunner interface {
	RunBefore(ctx context.Context, kind, action string, id int64, path string, userID int64) error
	RunAfter(ctx context.Context, kind, action string, id int64, path string, userID int64)
}

func runHookBefore(runner hookRunner, ctx context.Context, kind, action string, id int64, path string, userID int64) error {
	if runner == nil {
		return nil
	}
	return runner.RunBefore(ctx, hooks.Event{Kind: kind, Action: action, ID: id, Path: path, UserID: userID})
}

func runHookAfter(runner hookRunner, ctx context.Context, kind, action string, id int64, path string, userID int64) {
	if runner == nil {
		return
	}
	runner.RunAfter(ctx, hooks.Event{Kind: kind, Action: action, ID: id, Path: path, UserID: userID})
}
