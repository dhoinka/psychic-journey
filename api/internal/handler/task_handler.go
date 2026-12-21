package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type TaskHandler struct {
	store Store
}

func NewTaskHandler(store Store) *TaskHandler {
	return &TaskHandler{store: store}
}

func (h *TaskHandler) Create(c *echo.Context) error {
	ctx := c.Request().Context()
	slog.InfoContext(ctx, "TaskHandler: Received request for POST /tasks")
	input, err := decodeTask(c, false)
	if err != nil {
		return err
	}
	task := Task{Subtasks: []Subtask{}, Title: input.Title, Completed: input.Completed != nil && *input.Completed, DueDate: input.DueDate}
	if input.ListID != nil {
		task.ListID = *input.ListID
	}
	if input.Priority != nil {
		task.Priority = *input.Priority
	}
	if err := h.validateList(ctx, task.ListID); err != nil {
		return err
	}
	task.ID = uuid.NewString()
	task.SortDate = task.DateKey()
	if task.DueDate != nil && *task.DueDate == "" {
		task.DueDate = nil
	}
	task.CreatedAt = time.Now().UTC().Truncate(time.Microsecond)
	task.UpdatedAt = task.CreatedAt
	if err := h.store.CreateDocument(ctx, taskCollectionName, task.ID, task); err != nil {
		return taskStoreError(ctx, err)
	}
	return c.JSON(http.StatusCreated, task)
}

func (h *TaskHandler) List(c *echo.Context) error {
	ctx := c.Request().Context()
	slog.InfoContext(ctx, "TaskHandler: Received request for GET /tasks")
	if c.Request().URL.RawQuery != "" {
		return h.listPage(c)
	}
	tasks := []Task{}
	if err := h.store.ListDocuments(ctx, taskCollectionName, &tasks); err != nil {
		return taskStoreError(ctx, err)
	}
	for i := range tasks {
		tasks[i].normalizeSubtasks()
	}
	return c.JSON(http.StatusOK, tasks)
}

func (h *TaskHandler) Get(c *echo.Context) error {
	ctx := c.Request().Context()
	slog.InfoContext(ctx, "TaskHandler: Received request for GET /tasks/:id")
	id, err := taskID(c)
	if err != nil {
		return err
	}
	var task Task
	if err := h.store.GetDocument(ctx, taskCollectionName, id, &task); err != nil {
		return taskStoreError(ctx, err)
	}
	task.normalizeSubtasks()
	return c.JSON(http.StatusOK, task)
}

func (h *TaskHandler) Update(c *echo.Context) error {
	ctx := c.Request().Context()
	slog.InfoContext(ctx, "TaskHandler: Received request for PUT /tasks/:id")
	id, err := taskID(c)
	if err != nil {
		return err
	}
	input, err := decodeTask(c, true)
	if err != nil {
		return err
	}
	if input.ListID != nil {
		if err := h.validateList(ctx, *input.ListID); err != nil {
			return err
		}
	}
	return h.mutateTask(c, id, http.StatusOK, func(task *Task) error {
		task.Title = input.Title
		task.Completed = *input.Completed
		if task.Completed {
			for i := range task.Subtasks {
				task.Subtasks[i].Completed = true
			}
		}
		if input.ListID != nil {
			task.ListID = *input.ListID
		}
		if input.DueDate != nil {
			task.DueDate = input.DueDate
			if *input.DueDate == "" {
				task.DueDate = nil
			}
		}
		if input.Priority != nil {
			task.Priority = *input.Priority
		}
		return nil
	})
}

// Old documents have no subtasks field. Always return a JSON array.
func (task *Task) normalizeSubtasks() {
	if task.Subtasks == nil {
		task.Subtasks = []Subtask{}
	}
}

func (h *TaskHandler) mutateTask(c *echo.Context, id string, code int, change func(*Task) error) error {
	ctx := c.Request().Context()
	task, err := h.store.MutateTask(ctx, taskCollectionName, id, func(task *Task) error {
		task.normalizeSubtasks()
		task.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
		return change(task)
	})
	if errors.Is(err, errSubtaskNotFound) {
		return echo.NewHTTPError(http.StatusNotFound, errSubtaskNotFound.Error())
	}
	if err != nil {
		return taskStoreError(ctx, err)
	}
	return c.JSON(code, task)
}

func (h *TaskHandler) Delete(c *echo.Context) error {
	ctx := c.Request().Context()
	slog.InfoContext(ctx, "TaskHandler: Received request for DELETE /tasks/:id")
	id, err := taskID(c)
	if err != nil {
		return err
	}
	if err := h.store.MoveTask(ctx, taskCollectionName, trashCollectionName, id); err != nil && status.Code(err) != codes.NotFound {
		return taskStoreError(ctx, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *TaskHandler) Restore(c *echo.Context) error {
	ctx := c.Request().Context()
	id, err := taskID(c)
	if err != nil {
		return err
	}
	if err := h.store.MoveTask(ctx, trashCollectionName, taskCollectionName, id); err != nil {
		return taskStoreError(ctx, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func decodeTask(c *echo.Context, requireCompleted bool) (taskInput, error) {
	var input taskInput
	if err := decodeJSONBody(c, &input); err != nil {
		return taskInput{}, echo.NewHTTPError(http.StatusBadRequest, "invalid task body")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || (requireCompleted && input.Completed == nil) {
		return taskInput{}, echo.NewHTTPError(http.StatusBadRequest, "title is required; updates also require completed")
	}
	if input.DueDate != nil && *input.DueDate != "" {
		if !validDate(*input.DueDate) {
			return taskInput{}, echo.NewHTTPError(http.StatusBadRequest, "due_date must be a valid YYYY-MM-DD date")
		}
	}
	if input.Priority != nil && *input.Priority != "" && !validPriorities[*input.Priority] {
		return taskInput{}, echo.NewHTTPError(http.StatusBadRequest, "priority must be low, medium, or high")
	}
	input.Title = title
	return input, nil
}

func taskID(c *echo.Context) (string, error) {
	id := c.Param("id")
	if !validUUID(id) {
		return "", echo.NewHTTPError(http.StatusBadRequest, "invalid task ID")
	}
	return id, nil
}

func validUUID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

func taskStoreError(ctx context.Context, err error) error {
	if status.Code(err) == codes.NotFound {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}
	slog.ErrorContext(ctx, "Task storage operation failed", "error", err)
	return echo.NewHTTPError(http.StatusInternalServerError, "task storage operation failed")
}

func (h *TaskHandler) DeleteForever(c *echo.Context) error {
	id, err := taskID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if err := h.store.DeleteTrashedTask(ctx, trashCollectionName, id); err != nil {
		return taskStoreError(ctx, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *TaskHandler) EmptyTrash(c *echo.Context) error {
	ctx := c.Request().Context()
	if err := h.store.EmptyTrash(ctx, trashCollectionName); err != nil {
		return taskStoreError(ctx, err)
	}
	return c.NoContent(http.StatusNoContent)
}
