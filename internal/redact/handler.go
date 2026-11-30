package redact

import (
	"context"
	"log/slog"
)

// Handler wraps a slog.Handler and redacts every log message and string
// value before it is written: secret fields, public IP addresses and the
// device part of MAC addresses. Errors from routers can quote URLs and
// page text, so nothing reaches a log unredacted.
type Handler struct {
	next slog.Handler
}

// NewHandler returns a redacting Handler around next.
func NewHandler(next slog.Handler) *Handler { return &Handler{next: next} }

// Enabled implements slog.Handler.
func (h *Handler) Enabled(ctx context.Context, l slog.Level) bool { return h.next.Enabled(ctx, l) }

// Handle implements slog.Handler.
func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	out := slog.NewRecord(r.Time, r.Level, Log(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		out.AddAttrs(redactAttr(a))
		return true
	})
	return h.next.Handle(ctx, out)
}

// WithAttrs implements slog.Handler.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		clean[i] = redactAttr(a)
	}
	return &Handler{next: h.next.WithAttrs(clean)}
}

// WithGroup implements slog.Handler.
func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{next: h.next.WithGroup(name)}
}

func redactAttr(a slog.Attr) slog.Attr {
	if IsSecretKey(a.Key) {
		return slog.String(a.Key, Mask)
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindGroup:
		attrs := v.Group()
		clean := make([]any, len(attrs))
		for i, g := range attrs {
			clean[i] = redactAttr(g)
		}
		return slog.Group(a.Key, clean...)
	case slog.KindString:
		return slog.String(a.Key, Log(v.String()))
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return slog.String(a.Key, Log(err.Error()))
		}
		return slog.String(a.Key, Log(v.String()))
	}
	return slog.Attr{Key: a.Key, Value: v}
}

// Log redacts one log string. Unlike MACMasker it needs no state: it keeps
// the maker part of each MAC address and hides the rest.
func Log(s string) string {
	s = String(s)
	return macRe.ReplaceAllStringFunc(s, func(mac string) string {
		sep := mac[2:3]
		return mac[:8] + sep + "xx" + sep + "xx" + sep + "xx"
	})
}
