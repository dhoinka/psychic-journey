package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"strings"

	"github.com/labstack/echo/v5"
)

const maxJSONBodyBytes = 8 << 10

// decodeJSONBody decodes exactly one small application/json object. Detailed
// errors are kept internal; handlers intentionally return a generic 400.
func decodeJSONBody(ctx *echo.Context, destination any) error {
	contentType, _, err := mime.ParseMediaType(ctx.Request().Header.Get(echo.HeaderContentType))
	if err != nil || !strings.EqualFold(contentType, echo.MIMEApplicationJSON) {
		return errors.New("request content type must be application/json")
	}

	body, err := io.ReadAll(io.LimitReader(ctx.Request().Body, maxJSONBodyBytes+1))
	if err != nil {
		return fmt.Errorf("read request body: %w", err)
	}
	if len(body) > maxJSONBodyBytes {
		return fmt.Errorf("request body exceeds %d bytes", maxJSONBodyBytes)
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("request body must contain exactly one JSON value")
		}
		return fmt.Errorf("decode trailing request body: %w", err)
	}
	return nil
}
