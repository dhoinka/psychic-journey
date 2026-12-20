package logging_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"

	"github.com/dhoinka/psychic-journey/internal/logging"
)

func TestRequestLoggerMiddlewareDoesNotLogSuccessfulRequests(t *testing.T) {
	var output bytes.Buffer
	setDefaultLogger(t, logging.NewGCPLogger(&output))

	e := echo.New()
	e.Use(logging.RequestLoggerMiddleware())
	e.GET("/flags/:key", func(ctx *echo.Context) error {
		return ctx.NoContent(http.StatusNoContent)
	})

	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/flags/new_checkout", nil))

	assert.Equal(t, http.StatusNoContent, recorder.Code)
	assert.Empty(t, output.String())
}

func TestRequestLoggerMiddlewareLogsHandlerFailure(t *testing.T) {
	var output bytes.Buffer
	setDefaultLogger(t, logging.NewGCPLogger(&output))

	e := echo.New()
	e.Use(logging.RequestLoggerMiddleware())
	e.GET("/failure", func(*echo.Context) error {
		return errors.New("handler failed")
	})

	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/failure", nil))

	entry := decodeLogEntry(t, output.Bytes())
	assert.Equal(t, "ERROR", entry["severity"])
	assert.Equal(t, "HTTP request failed", entry["message"])
	assert.Equal(t, float64(http.StatusInternalServerError), entry["status"])
	assert.Equal(t, "handler failed", entry["error"])
}

func TestTraceMiddlewareCorrelatesContextualLogsWithCloudRunRequest(t *testing.T) {
	for _, tc := range []struct {
		name      string
		header    string
		value     string
		wantTrace string
	}{
		{
			name:      "Cloud Trace header",
			header:    "X-Cloud-Trace-Context",
			value:     "105445aa7843bc8bf206b12000100000/1;o=1",
			wantTrace: "projects/test-project/traces/105445aa7843bc8bf206b12000100000",
		},
		{
			name:      "Cloud Run header without span ID",
			header:    "X-Cloud-Trace-Context",
			value:     "105445aa7843bc8bf206b12000100000;o=1",
			wantTrace: "projects/test-project/traces/105445aa7843bc8bf206b12000100000",
		},
		{
			name:      "W3C trace context",
			header:    "traceparent",
			value:     "00-105445aa7843bc8bf206b12000100000-0000000000000001-01",
			wantTrace: "projects/test-project/traces/105445aa7843bc8bf206b12000100000",
		},
		{
			name:   "Cloud Logging resource is not a trace header",
			header: "X-Cloud-Trace-Context",
			value:  "projects/test-project/traces/105445aa7843bc8bf206b12000100000",
		},
		{
			name:   "zero trace ID",
			header: "X-Cloud-Trace-Context",
			value:  "00000000000000000000000000000000/1;o=1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			logger := logging.NewGCPLogger(&output)
			setDefaultLogger(t, logger)

			e := echo.New()
			e.Use(logging.TraceMiddleware("test-project"))
			e.GET("/", func(ctx *echo.Context) error {
				slog.InfoContext(ctx.Request().Context(), "request handled")
				return ctx.NoContent(204)
			})

			request := httptest.NewRequest("GET", "/", nil)
			request.Header.Set(tc.header, tc.value)
			recorder := httptest.NewRecorder()
			e.ServeHTTP(recorder, request)

			var entry map[string]any
			assert.NoError(t, json.Unmarshal(output.Bytes(), &entry))
			if tc.wantTrace == "" {
				assert.NotContains(t, entry, "logging.googleapis.com/trace")
			} else {
				assert.Equal(t, tc.wantTrace, entry["logging.googleapis.com/trace"])
			}
			assert.Equal(t, "INFO", entry["severity"])
			assert.Equal(t, "request handled", entry["message"])
			assert.NotEmpty(t, entry["time"])
		})
	}
}

func setDefaultLogger(t *testing.T, logger *slog.Logger) {
	t.Helper()
	defaultLogger := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() {
		slog.SetDefault(defaultLogger)
	})
}

func decodeLogEntry(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var entry map[string]any
	assert.NoError(t, json.Unmarshal(data, &entry))
	return entry
}
