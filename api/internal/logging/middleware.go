package logging

import (
	"context"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// RequestLoggerMiddleware logs structured handler errors.
func RequestLoggerMiddleware() echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogLatency:   true,
		LogMethod:    true,
		LogRoutePath: true,
		LogStatus:    true,
		HandleError:  true,
		LogValuesFunc: func(ctx *echo.Context, values middleware.RequestLoggerValues) error {
			if values.Error == nil {
				return nil
			}

			slog.ErrorContext(ctx.Request().Context(), "HTTP request failed",
				"method", values.Method,
				"route", values.RoutePath,
				"status", values.Status,
				"duration", values.Latency,
				"error", values.Error,
			)
			return nil
		},
	})
}

// TraceMiddleware adds the Cloud Run trace to the request's standard context.
func TraceMiddleware(projectID string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx *echo.Context) error {
			if traceID := traceIDFromRequest(ctx.Request()); traceID != "" && projectID != "" {
				requestContext := context.WithValue(
					ctx.Request().Context(),
					traceContextKey{},
					"projects/"+projectID+"/traces/"+traceID,
				)
				ctx.SetRequest(ctx.Request().WithContext(requestContext))
			}
			return next(ctx)
		}
	}
}

func traceIDFromRequest(request *http.Request) string {
	traceID := strings.TrimSpace(request.Header.Get("X-Cloud-Trace-Context"))
	if delimiter := strings.IndexAny(traceID, "/;"); delimiter >= 0 {
		traceID = traceID[:delimiter]
	}
	if validTraceID(traceID) {
		return strings.ToLower(traceID)
	}

	parts := strings.Split(request.Header.Get("traceparent"), "-")
	if len(parts) == 4 && validTraceID(parts[1]) {
		return strings.ToLower(parts[1])
	}
	return ""
}

func validTraceID(traceID string) bool {
	if len(traceID) != 32 || traceID == "00000000000000000000000000000000" {
		return false
	}
	_, err := hex.DecodeString(traceID)
	return err == nil
}
