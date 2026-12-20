package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/echotest"
	"github.com/stretchr/testify/require"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func TestPaginatedList(t *testing.T) {
	store := newMockStore()
	listID, id := uuid.NewString(), uuid.NewString()
	date := "2026-12-11"
	values := url.Values{"limit": {"1"}, "list_id": {listID}, "completed": {"false"}, "due_before": {date}, "q": {" GroCERy "}}
	store.readTasksFn = func(_ context.Context, tasks, lists string, q handler.TaskQuery) (handler.TaskPage, error) {
		require.Equal(t, "tasks", tasks)
		require.Equal(t, "task_lists", lists)
		require.Equal(t, listID, q.ListID)
		require.Equal(t, date, q.Through)
		require.Equal(t, "grocery", q.Search)
		require.NotNil(t, q.Completed)
		require.False(t, *q.Completed)
		require.Equal(t, 1, q.Limit)
		if values.Has("cursor") {
			require.Equal(t, id, q.AfterID)
			require.Equal(t, date, q.AfterDate)
			return handler.TaskPage{}, nil
		}
		return handler.TaskPage{Tasks: []handler.Task{{ID: id, DueDate: &date}, {ID: uuid.NewString()}}, Total: 6, Completed: 3}, nil
	}
	get := func() handler.TaskPage {
		c, rec := echotest.ContextConfig{QueryValues: values}.ToContextRecorder(t)
		require.NoError(t, handler.NewTaskHandler(store).List(c))
		require.Equal(t, http.StatusOK, rec.Code)
		var page handler.TaskPage
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
		return page
	}
	first := get()
	require.Len(t, first.Tasks, 1)
	require.NotNil(t, first.Tasks[0].Subtasks)
	require.Equal(t, int64(6), first.Total)
	require.Equal(t, int64(3), first.Completed)
	require.NotEmpty(t, first.NextCursor)
	values.Set("cursor", first.NextCursor)
	last := get()
	require.Empty(t, last.NextCursor)
	require.Equal(t, []handler.Task{}, last.Tasks)
}

func TestInvalidTaskPage(t *testing.T) {
	for _, raw := range []string{"limit=0", "limit=101", "limit=1&limit=2", "list_id=x", "completed=0", "cursor=bad", "scheduled=maybe", "due_before=2026-02-29", "other=foo"} {
		t.Run(raw, func(t *testing.T) {
			c := echotest.ContextConfig{}.ToContext(t)
			c.Request().URL.RawQuery = raw
			err := handler.NewTaskHandler(newMockStore()).List(c)
			var httpErr *echo.HTTPError
			require.ErrorAs(t, err, &httpErr)
			require.Equal(t, http.StatusBadRequest, httpErr.StatusCode())
		})
	}
}
