package handler_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/echotest"
	"github.com/stretchr/testify/require"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func TestCreateSubtaskRetry(t *testing.T) {
	store := newMockStore()
	id := uuid.NewString()
	existing := handler.Subtask{ID: uuid.NewString(), Title: "Concurrent addition"}
	store.mutateTaskFn = func(_ context.Context, collection, docID string, change func(*handler.Task) error) (handler.Task, error) {
		require.Equal(t, "tasks", collection)
		require.Equal(t, id, docID)
		initial := handler.Task{ID: id}
		require.NoError(t, change(&initial))
		require.Len(t, initial.Subtasks, 1)
		// Firestore can retry with a different snapshot after a conflicting write.
		latest := handler.Task{ID: id, Subtasks: []handler.Subtask{existing}}
		require.NoError(t, change(&latest))
		require.Equal(t, []handler.Subtask{existing, initial.Subtasks[0]}, latest.Subtasks)
		return latest, nil
	}
	c, rec := echotest.ContextConfig{PathValues: echo.PathValues{{Name: "id", Value: id}}, JSONBody: []byte(`{"title":"New step"}`)}.ToContextRecorder(t)
	require.NoError(t, handler.NewTaskHandler(store).CreateSubtask(c))
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Contains(t, rec.Body.String(), existing.ID)
}

func TestSubtaskStorageError(t *testing.T) {
	store := newMockStore()
	id := uuid.NewString()
	store.mutateTaskFn = func(_ context.Context, collection, docID string, _ func(*handler.Task) error) (handler.Task, error) {
		require.Equal(t, "tasks", collection)
		require.Equal(t, id, docID)
		return handler.Task{}, errors.New("private storage details")
	}
	c := echotest.ContextConfig{PathValues: echo.PathValues{{Name: "id", Value: id}, {Name: "subtaskId", Value: uuid.NewString()}}, JSONBody: []byte(`{"completed":false}`)}.ToContext(t)
	err := handler.NewTaskHandler(store).UpdateSubtask(c)
	var httpErr *echo.HTTPError
	require.ErrorAs(t, err, &httpErr)
	require.Equal(t, http.StatusInternalServerError, httpErr.StatusCode())
	require.NotContains(t, httpErr.Error(), "private storage details")
}
