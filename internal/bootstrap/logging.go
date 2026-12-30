package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"regexp"
	"slices"
)

// ServerLogger preserves event names, counters and audit identifiers.
// Messages must be constant. Unreviewed attributes are private by default.
// Further handlers receive the same cleaned records.
func ServerLogger(out io.Writer, level slog.Level, more ...slog.Handler) *slog.Logger {
	return slog.New(serverHandler{fanout(append([]slog.Handler{slog.NewTextHandler(out, &slog.HandlerOptions{Level: level})}, more...))})
}

type fanout []slog.Handler

func (f fanout) Enabled(ctx context.Context, level slog.Level) bool {
	return slices.ContainsFunc(f, func(h slog.Handler) bool { return h.Enabled(ctx, level) })
}

func (f fanout) Handle(ctx context.Context, r slog.Record) error {
	var err error
	for _, h := range f {
		if h.Enabled(ctx, r.Level) {
			err = errors.Join(err, h.Handle(ctx, r.Clone()))
		}
	}
	return err
}

func (f fanout) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make(fanout, len(f))
	for i, h := range f {
		next[i] = h.WithAttrs(attrs)
	}
	return next
}

func (f fanout) WithGroup(name string) slog.Handler {
	next := make(fanout, len(f))
	for i, h := range f {
		next[i] = h.WithGroup(name)
	}
	return next
}

type serverHandler struct{ slog.Handler }

var logIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,80}$`)

var logRoute = regexp.MustCompile(`^[A-Z]{3,7} /[a-zA-Z0-9_./{}*:-]{0,150}$`)

var sqlState = regexp.MustCompile(`^[0-9A-Z]{5}$`)

// errorType names the cause below the wrapping errors, never its text.
func errorType(value any) string {
	err, ok := value.(error)
	if !ok {
		return fmt.Sprintf("%T", value)
	}
	if errors.Is(err, context.Canceled) {
		return "context.Canceled"
	}
	for range 32 {
		next := errors.Unwrap(err)
		if joined, ok := err.(interface{ Unwrap() []error }); ok && len(joined.Unwrap()) > 0 {
			next = joined.Unwrap()[0]
		}
		if next == nil {
			break
		}
		err = next
	}
	return fmt.Sprintf("%T", err)
}

// errorCode is the SQLSTATE of a database error, for example 23505.
func errorCode(a slog.Attr) (slog.Attr, bool) {
	err, ok := a.Value.Any().(error)
	var database interface{ SQLState() string }
	if !ok || !errors.As(err, &database) || !sqlState.MatchString(database.SQLState()) {
		return slog.Attr{}, false
	}
	return slog.String("error_code", database.SQLState()), true
}

// Only the trusted system-write event carries the bundle audit reason.
var auditReason = regexp.MustCompile(`^[a-zA-Z0-9_.-]+: [a-zA-Z0-9_.: -]{1,120}$`)

func publicAttr(a slog.Attr, event string) slog.Attr {
	switch a.Key {
	case "reason":
		if event == "bundle system write" && a.Value.Kind() == slog.KindString && auditReason.MatchString(a.Value.String()) {
			return a
		}
	case "error", "err", "panic":
		return slog.String("error_type", errorType(a.Value.Any()))
	case "route":
		if event == "admin request failed" && a.Value.Kind() == slog.KindString && logRoute.MatchString(a.Value.String()) {
			return a
		}
	case "bundle", "operation", "job", "kind", "event", "error_type":
		if a.Value.Kind() == slog.KindString && logIdentifier.MatchString(a.Value.String()) {
			return a
		}
	case "id", "user", "site", "site_id", "document", "document_id", "asset", "asset_id", "object", "campaign", "delivery", "flow", "line", "count", "bytes", "deleted", "elements", "candidates", "purged", "versions_deleted", "keep_days", "max", "admin_only", "from_disk":
		switch a.Value.Kind() {
		case slog.KindInt64, slog.KindUint64, slog.KindBool:
			return a
		}
	}
	return slog.Attr{}
}

func (h serverHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		if safe := publicAttr(a, r.Message); !safe.Equal(slog.Attr{}) {
			clean.AddAttrs(safe)
			if code, ok := errorCode(a); ok {
				clean.AddAttrs(code)
			}
		}
		return true
	})
	return h.Handler.Handle(ctx, clean)
}

func (h serverHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	keep := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		if safe := publicAttr(a, ""); !safe.Equal(slog.Attr{}) {
			keep = append(keep, safe)
		}
	}
	return serverHandler{h.Handler.WithAttrs(keep)}
}

// Group names and their arbitrary payloads are not approved audit fields.
func (h serverHandler) WithGroup(string) slog.Handler { return discardGroup{h} }

type discardGroup struct{ serverHandler }

func (h discardGroup) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h discardGroup) Handle(ctx context.Context, r slog.Record) error {
	return h.Handler.Handle(ctx, slog.NewRecord(r.Time, r.Level, r.Message, r.PC))
}

// net/http panic reports can contain request data and a full stack trace.
type diagnosticWriter struct{ logger *slog.Logger }

func (w diagnosticWriter) Write(p []byte) (int, error) {
	w.logger.Error("HTTP server diagnostic suppressed")
	return len(p), nil
}
func HTTPErrorLog(logger *slog.Logger) *log.Logger { return log.New(diagnosticWriter{logger}, "", 0) }
