package bootstrap

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"regexp"
)

// ServerLogger preserves event names, counters and audit identifiers.
// Messages must be constant. Unreviewed attributes are private by default.
func ServerLogger(out io.Writer, level slog.Level) *slog.Logger {
	return slog.New(serverHandler{slog.NewTextHandler(out, &slog.HandlerOptions{Level: level})})
}

type serverHandler struct{ slog.Handler }

var logIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_.:-]{1,80}$`)

// Only the trusted system-write event carries the bundle audit reason.
var auditReason = regexp.MustCompile(`^[a-zA-Z0-9_.-]+: [a-zA-Z0-9_.: -]{1,120}$`)

func publicAttr(a slog.Attr, event string) slog.Attr {
	switch a.Key {
	case "reason":
		if event == "bundle system write" && a.Value.Kind() == slog.KindString && auditReason.MatchString(a.Value.String()) {
			return a
		}
	case "error", "err", "panic":
		return slog.String("error_type", fmt.Sprintf("%T", a.Value.Any()))
	case "bundle", "operation", "job", "kind", "event", "error_type":
		if a.Value.Kind() == slog.KindString && logIdentifier.MatchString(a.Value.String()) {
			return a
		}
	case "id", "user", "site", "site_id", "document", "document_id", "asset", "asset_id", "object", "campaign", "delivery", "flow", "count", "bytes", "deleted", "elements", "candidates", "purged", "versions_deleted", "keep_days", "max", "admin_only", "from_disk":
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
