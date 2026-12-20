package handler

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

var errSubtaskNotFound = errors.New("subtask not found")

func (h *TaskHandler) CreateSubtask(c *echo.Context) error {
	id, err := taskID(c)
	if err != nil {
		return err
	}
	var input struct {
		Title string `json:"title"`
	}
	if err := decodeJSONBody(c, &input); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid subtask body")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "subtask title is required")
	}
	subtask := Subtask{ID: uuid.NewString(), Title: title}
	return h.mutateTask(c, id, http.StatusCreated, func(task *Task) error {
		task.Subtasks = append(task.Subtasks, subtask)
		task.Completed = false
		return nil
	})
}

func (h *TaskHandler) UpdateSubtask(c *echo.Context) error {
	var input struct {
		Title     *string `json:"title"`
		Completed *bool   `json:"completed"`
	}
	if err := decodeJSONBody(c, &input); err != nil || (input.Title == nil && input.Completed == nil) {
		return echo.NewHTTPError(http.StatusBadRequest, "provide a subtask title or completion state")
	}
	if input.Title != nil {
		*input.Title = strings.TrimSpace(*input.Title)
		if *input.Title == "" {
			return echo.NewHTTPError(http.StatusBadRequest, "subtask title is required")
		}
	}
	return h.mutateSubtask(c, func(task *Task, index int) {
		child := &task.Subtasks[index]
		if input.Title != nil {
			child.Title = *input.Title
		}
		// Renames and no-op updates must preserve a manually reopened parent.
		if input.Completed != nil && child.Completed != *input.Completed {
			child.Completed = *input.Completed
			task.syncCompletion()
		}
	})
}

func (h *TaskHandler) DeleteSubtask(c *echo.Context) error {
	return h.mutateSubtask(c, func(task *Task, index int) {
		task.Subtasks = slices.Delete(task.Subtasks, index, index+1)
		task.syncCompletion()
	})
}

func (h *TaskHandler) mutateSubtask(c *echo.Context, change func(*Task, int)) error {
	id, err := taskID(c)
	if err != nil {
		return err
	}
	childID := c.Param("subtaskId")
	if !validUUID(childID) {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid subtask ID")
	}
	return h.mutateTask(c, id, http.StatusOK, func(task *Task) error {
		index := slices.IndexFunc(task.Subtasks, func(child Subtask) bool { return child.ID == childID })
		if index < 0 {
			return errSubtaskNotFound
		}
		change(task, index)
		return nil
	})
}

func (task *Task) syncCompletion() {
	if len(task.Subtasks) > 0 {
		task.Completed = !slices.ContainsFunc(task.Subtasks, func(child Subtask) bool { return !child.Completed })
	}
}
