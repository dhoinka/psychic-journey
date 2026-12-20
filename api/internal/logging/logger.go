package logging

import (
	"context"
	"io"
	"log/slog"
)

const cloudTraceKey = "logging.googleapis.com/trace"

type traceContextKey struct{}

type traceHandler struct {
	slog.Handler
}

// NewGCPLogger creates a slog logger whose JSON fields are recognized by Cloud Logging.
func NewGCPLogger(writer io.Writer) *slog.Logger {
	opts := &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			switch attr.Key {
			case slog.LevelKey:
				level := attr.Value.Any().(slog.Level)
				switch level {
				case slog.LevelDebug:
					return slog.String("severity", "DEBUG")
				case slog.LevelInfo:
					return slog.String("severity", "INFO")
				case slog.LevelWarn:
					return slog.String("severity", "WARNING")
				case slog.LevelError:
					return slog.String("severity", "ERROR")
				default:
					return slog.String("severity", "DEFAULT")
				}
			case slog.MessageKey:
				return slog.String("message", attr.Value.String())
			default:
				return attr
			}
		},
	}

	return slog.New(&traceHandler{Handler: slog.NewJSONHandler(writer, opts)})
}

func (h *traceHandler) Handle(ctx context.Context, record slog.Record) error {
	if trace, ok := ctx.Value(traceContextKey{}).(string); ok {
		record.AddAttrs(slog.String(cloudTraceKey, trace))
	}
	return h.Handler.Handle(ctx, record)
}

func (h *traceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *traceHandler) WithGroup(name string) slog.Handler {
	return &traceHandler{Handler: h.Handler.WithGroup(name)}
}
