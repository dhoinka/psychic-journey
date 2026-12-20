package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *TaskHandler) ListTaskLists(c *echo.Context) error {
	ctx := c.Request().Context()
	lists := []TaskList{}
	if err := h.store.ListDocuments(ctx, listCollectionName, &lists); err != nil {
		return listStoreError(ctx, err)
	}
	return c.JSON(http.StatusOK, lists)
}

func (h *TaskHandler) CreateTaskList(c *echo.Context) error {
	ctx := c.Request().Context()
	var input struct {
		Name string `json:"name"`
	}
	if err := decodeJSONBody(c, &input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid list body")
	}
	name := strings.TrimSpace(input.Name)
	if err := validateListName(name); err != nil {
		return err
	}
	list := TaskList{ID: uuid.NewString(), Name: name}
	if err := h.store.CreateDocument(ctx, listCollectionName, list.ID, list); err != nil {
		return listStoreError(ctx, err)
	}
	return c.JSON(http.StatusCreated, list)
}

func (h *TaskHandler) UpdateTaskList(c *echo.Context) error {
	id := c.Param("id")
	if !validUUID(id) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid list ID")
	}
	var input struct {
		Name     *string `json:"name"`
		Archived *bool   `json:"archived"`
	}
	if err := decodeJSONBody(c, &input); err != nil || (input.Name == nil && input.Archived == nil) {
		return echo.NewHTTPError(http.StatusBadRequest, "provide a list name or archive state")
	}
	fields := make(map[string]any)
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if err := validateListName(name); err != nil {
			return err
		}
		fields["name"] = name
	}
	if input.Archived != nil {
		fields["archived"] = *input.Archived
	}
	ctx := c.Request().Context()
	if err := h.store.UpdateDocument(ctx, listCollectionName, id, fields); err != nil {
		return listStoreError(ctx, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func validateListName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return echo.NewHTTPError(http.StatusBadRequest, "list name must contain 1 to 80 characters")
	}
	return nil
}

func (h *TaskHandler) validateList(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	if !validUUID(id) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid list ID")
	}
	var list TaskList
	if err := h.store.GetDocument(ctx, listCollectionName, id, &list); err != nil {
		return listStoreError(ctx, err)
	}
	return nil
}

func listStoreError(ctx context.Context, err error) error {
	if status.Code(err) == codes.NotFound {
		return echo.NewHTTPError(http.StatusNotFound, "list not found")
	}
	slog.ErrorContext(ctx, "List storage operation failed", "error", err)
	return echo.NewHTTPError(http.StatusInternalServerError, "list storage operation failed")
}
