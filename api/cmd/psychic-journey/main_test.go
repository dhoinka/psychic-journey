package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func taskRequester(t *testing.T, store *routeStore) func(method, path, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	registerTaskRoutes(e, handler.NewTaskHandler(store))

	return func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		require.Equal(t, want, rec.Code, rec.Body.String())
		return rec
	}
}

func TestTaskRoutes(t *testing.T) {
	store := &routeStore{t: t}
	request := taskRequester(t, store)
	request(http.MethodGet, "/healthz", "", http.StatusNoContent)
	require.JSONEq(t, `{"tasks":[],"next_cursor":"","total":0,"completed":0}`, request(http.MethodGet, "/tasks?limit=50", "", http.StatusOK).Body.String())
	require.JSONEq(t, "[]", request(http.MethodGet, "/tasks", "", http.StatusOK).Body.String())
	request(http.MethodPost, "/tasks", `{"title":"Buy milk","due_date":"2027-02-29"}`, http.StatusBadRequest)
	created := request(http.MethodPost, "/tasks", `{"title":"  Buy milk  ","due_date":"2028-02-29"}`, http.StatusCreated)
	var task handler.Task
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &task))
	require.NotEmpty(t, task.ID)
	require.Equal(t, "Buy milk", task.Title)
	require.False(t, task.Completed)
	require.NotNil(t, task.DueDate)
	require.Equal(t, "2028-02-29", *task.DueDate)
	require.False(t, task.CreatedAt.IsZero())
	require.Equal(t, task.CreatedAt, task.UpdatedAt)
	path := "/tasks/" + task.ID
	require.JSONEq(t, created.Body.String(), request(http.MethodGet, path, "", http.StatusOK).Body.String())
	require.JSONEq(t, "["+created.Body.String()+"]", request(http.MethodGet, "/tasks", "", http.StatusOK).Body.String())
	request(http.MethodPut, path, `{"title":"Buy oats","completed":true}`, http.StatusOK)
	updated := request(http.MethodPut, path, `{"title":"Buy oats","completed":false}`, http.StatusOK)
	var updatedTask handler.Task
	require.NoError(t, json.Unmarshal(updated.Body.Bytes(), &updatedTask))
	require.Equal(t, task.CreatedAt, updatedTask.CreatedAt)
	require.Equal(t, task.DueDate, updatedTask.DueDate)
	require.False(t, updatedTask.UpdatedAt.Before(task.UpdatedAt))
	require.JSONEq(t, updated.Body.String(), request(http.MethodGet, path, "", http.StatusOK).Body.String())
	require.False(t, store.task.Completed)
	rescheduled := request(http.MethodPut, path, `{"title":"Buy oats","completed":false,"due_date":"2028-03-01"}`, http.StatusOK)
	require.Contains(t, rescheduled.Body.String(), `"due_date":"2028-03-01"`)
	cleared := request(http.MethodPut, path, `{"title":"Buy oats","completed":false,"due_date":""}`, http.StatusOK)
	require.NotContains(t, cleared.Body.String(), `"due_date"`)
	request(http.MethodPut, path, `{"title":"Buy oats"}`, http.StatusBadRequest)
	request(http.MethodDelete, path, "", http.StatusNoContent)
	request(http.MethodDelete, path, "", http.StatusNoContent)
	request(http.MethodGet, path, "", http.StatusNotFound)
	request(http.MethodPut, path, `{"title":"Buy oats","completed":true}`, http.StatusNotFound)
	undated := request(http.MethodPost, "/tasks", `{"title":"Buy milk"}`, http.StatusCreated)
	require.NotContains(t, undated.Body.String(), `"due_date"`)
	undatedPath := "/tasks/" + store.task.ID
	require.Empty(t, store.task.ListID)
	require.Contains(t, undated.Body.String(), `"list_id":""`)
	require.Contains(t, request(http.MethodGet, undatedPath, "", http.StatusOK).Body.String(), `"list_id":""`)
	require.Contains(t, request(http.MethodGet, "/tasks", "", http.StatusOK).Body.String(), `"list_id":""`)

	require.JSONEq(t, `[]`, request(http.MethodGet, "/lists", "", http.StatusOK).Body.String())
	request(http.MethodPost, "/lists", `{"name":" "}`, http.StatusBadRequest)
	createdList := request(http.MethodPost, "/lists", `{"name":"  Groceries  "}`, http.StatusCreated)
	require.Equal(t, "Groceries", store.list.Name)
	require.JSONEq(t, `[`+createdList.Body.String()+`]`, request(http.MethodGet, "/lists", "", http.StatusOK).Body.String())
	request(http.MethodPut, undatedPath, `{"title":"Buy milk","completed":false,"list_id":"invalid"}`, http.StatusBadRequest)
	request(http.MethodPut, undatedPath, `{"title":"Buy milk","completed":false,"list_id":"00000000-0000-0000-0000-000000000000"}`, http.StatusNotFound)
	require.Empty(t, store.task.ListID)
	request(http.MethodPut, undatedPath, `{"title":"Buy milk","completed":false,"due_date":"2028-03-01","list_id":"`+store.list.ID+`"}`, http.StatusOK)
	request(http.MethodPut, undatedPath, `{"title":"Buy milk","completed":true}`, http.StatusOK)
	require.Equal(t, store.list.ID, store.task.ListID)
	request(http.MethodPut, undatedPath, `{"title":"Buy milk","completed":true,"list_id":""}`, http.StatusOK)
	require.Empty(t, store.task.ListID)
	require.NotNil(t, store.task.DueDate)
	require.Equal(t, "2028-03-01", *store.task.DueDate)
	request(http.MethodPost, "/tasks", `{"title":"Buy apples","list_id":"`+store.list.ID+`"}`, http.StatusCreated)
	require.Equal(t, store.list.ID, store.task.ListID)

	listPath := "/lists/" + store.list.ID
	request(http.MethodPatch, "/lists/invalid", `{"archived":true}`, http.StatusBadRequest)
	request(http.MethodPatch, "/lists/00000000-0000-0000-0000-000000000000", `{"archived":true}`, http.StatusNotFound)
	request(http.MethodPatch, listPath, `{}`, http.StatusBadRequest)
	request(http.MethodPatch, listPath, `{"name":" "}`, http.StatusBadRequest)
	request(http.MethodPatch, listPath, `{"archived":true}`, http.StatusNoContent)
	require.True(t, store.list.Archived)
	require.Equal(t, "Groceries", store.list.Name)
	request(http.MethodPatch, listPath, `{"name":"  Shopping  "}`, http.StatusNoContent)
	require.True(t, store.list.Archived)
	require.Equal(t, "Shopping", store.list.Name)
	require.Contains(t, request(http.MethodGet, "/lists", "", http.StatusOK).Body.String(), `"archived":true`)
	request(http.MethodPatch, listPath, `{"archived":false}`, http.StatusNoContent)
	require.False(t, store.list.Archived)
	require.Equal(t, "Shopping", store.list.Name)
	require.Equal(t, store.list.ID, store.task.ListID)
}

type routeStore struct {
	t     *testing.T
	task  handler.Task
	trash handler.Task
	list  handler.TaskList
}

func (s *routeStore) ListDocuments(_ context.Context, collection string, destination any) error {
	if collection == "task_lists" {
		if s.list.ID != "" {
			*destination.(*[]handler.TaskList) = []handler.TaskList{s.list}
		}
		return nil
	}
	require.Equal(s.t, "tasks", collection)
	if s.task.ID != "" {
		*destination.(*[]handler.Task) = []handler.Task{s.task}
	}
	return nil
}

func (s *routeStore) CreateDocument(_ context.Context, collection, id string, data any) error {
	if collection == "task_lists" {
		s.list = data.(handler.TaskList)
		require.NotEmpty(s.t, id)
		require.Equal(s.t, id, s.list.ID)
		return nil
	}
	require.Equal(s.t, "tasks", collection)
	s.task = data.(handler.Task)
	require.Equal(s.t, id, s.task.ID)
	return nil
}

func (s *routeStore) GetDocument(_ context.Context, collection, id string, destination any) error {
	if collection == "task_lists" {
		if s.list.ID != id {
			return status.Error(codes.NotFound, "missing list")
		}
		*destination.(*handler.TaskList) = s.list
		return nil
	}
	require.Equal(s.t, "tasks", collection)
	if s.task.ID != id {
		return status.Error(codes.NotFound, "missing task")
	}
	*destination.(*handler.Task) = s.task
	return nil
}

func (s *routeStore) UpdateDocument(_ context.Context, collection, id string, fields map[string]any) error {
	require.Equal(s.t, "task_lists", collection)

	if s.list.ID != id {
		return status.Error(codes.NotFound, "missing list")
	}
	if name, ok := fields["name"]; ok {
		s.list.Name = name.(string)
	}
	if archived, ok := fields["archived"]; ok {
		s.list.Archived = archived.(bool)
	}
	return nil
}

func (s *routeStore) MutateTask(ctx context.Context, collection, id string, change func(*handler.Task) error) (handler.Task, error) {
	var task handler.Task
	if err := s.GetDocument(ctx, collection, id, &task); err != nil {
		return handler.Task{}, err
	}
	task.Subtasks = slices.Clone(task.Subtasks)
	if err := change(&task); err != nil {
		return handler.Task{}, err
	}
	s.task = task
	return task, nil
}

func (s *routeStore) MoveTask(_ context.Context, from, to, id string) error {
	src, dst := &s.task, &s.trash
	if from == "task_trash" {
		require.Equal(s.t, "tasks", to)
		src, dst = dst, src
	} else {
		require.Equal(s.t, "tasks", from)
		require.Equal(s.t, "task_trash", to)
	}
	if src.ID != id {
		return status.Error(codes.NotFound, "missing")
	}
	*dst, *src = *src, handler.Task{}
	return nil
}

func (s *routeStore) DeleteTrashedTask(_ context.Context, collection, id string) error {
	require.Equal(s.t, "task_trash", collection)
	if s.trash.ID == id {
		s.trash = handler.Task{}
	}
	return nil
}
func (s *routeStore) EmptyTrash(_ context.Context, collection string) error {
	require.Equal(s.t, "task_trash", collection)
	s.trash = handler.Task{}
	return nil
}

func TestPermanentDeletion(t *testing.T) {
	active := handler.Task{ID: uuid.NewString()}
	deleted := handler.Task{ID: uuid.NewString()}
	store := &routeStore{t: t, task: active, trash: deleted}
	request := taskRequester(t, store)
	request(http.MethodDelete, "/tasks/invalid/permanent", "", http.StatusBadRequest)
	request(http.MethodDelete, "/tasks/"+active.ID+"/permanent", "", http.StatusNoContent)
	require.Equal(t, deleted, store.trash)
	request(http.MethodDelete, "/tasks/"+deleted.ID+"/permanent", "", http.StatusNoContent)
	require.Empty(t, store.trash)
	request(http.MethodPost, "/tasks/"+deleted.ID+"/restore", "", http.StatusNotFound)
	store.trash = deleted
	request(http.MethodDelete, "/tasks/trash", "", http.StatusNoContent)
	require.Empty(t, store.trash)
	require.Equal(t, active, store.task)
}

func TestTrashRoundTrip(t *testing.T) {
	day := "2028-01-02"
	task := handler.Task{ID: uuid.NewString(), Title: "Plan", ListID: uuid.NewString(), DueDate: &day, Subtasks: []handler.Subtask{{ID: uuid.NewString(), Title: "Step", Completed: true}}}
	store := &routeStore{t: t, task: task}
	request := taskRequester(t, store)
	path := "/tasks/" + task.ID
	request(http.MethodDelete, path, "", http.StatusNoContent)
	request(http.MethodGet, path, "", http.StatusNotFound)
	require.Contains(t, request(http.MethodGet, "/tasks?trash=true", "", http.StatusOK).Body.String(), task.ID)
	request(http.MethodPost, path+"/restore", "", http.StatusNoContent)
	require.Equal(t, task, store.task)
	require.Empty(t, store.trash)
	request(http.MethodPost, path+"/restore", "", http.StatusNotFound)
	require.Equal(t, task, store.task)
}

func TestSubtaskRoutes(t *testing.T) {
	day := "2028-01-02"
	parent := handler.Task{ID: uuid.NewString(), Title: "Plan", ListID: uuid.NewString(), DueDate: &day, Completed: true}
	store := &routeStore{t: t, task: parent}
	request := taskRequester(t, store)
	taskPath := "/tasks/" + parent.ID
	path := taskPath + "/subtasks"
	// Simulate a legacy document with no subtasks field.
	for _, endpoint := range []string{"/tasks", taskPath} {
		require.Contains(t, request(http.MethodGet, endpoint, "", http.StatusOK).Body.String(), `"subtasks":[]`)
	}
	mutate := func(method, endpoint, body string, want int) handler.Task {
		t.Helper()
		response := request(method, endpoint, body, want)
		var task handler.Task
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &task))
		require.Equal(t, store.task, task)
		require.Equal(t, parent.ListID, task.ListID)
		require.Equal(t, parent.DueDate, task.DueDate)
		return task
	}
	task := mutate(http.MethodPost, path, `{"title":"  First  "}`, http.StatusCreated)
	require.False(t, task.Completed)
	require.Len(t, task.Subtasks, 1)
	first := task.Subtasks[0]
	require.NoError(t, uuid.Validate(first.ID))
	require.Equal(t, "First", first.Title)
	require.False(t, first.Completed)
	firstPath := path + "/" + first.ID
	task = mutate(http.MethodPost, path, `{"title":"Second"}`, http.StatusCreated)
	require.Len(t, task.Subtasks, 2)
	require.Equal(t, first, task.Subtasks[0])
	require.NotEqual(t, first.ID, task.Subtasks[1].ID)
	secondPath := path + "/" + task.Subtasks[1].ID
	task = mutate(http.MethodPatch, firstPath, `{"title":"  Revised ","completed":true}`, http.StatusOK)
	require.Equal(t, "Revised", task.Subtasks[0].Title)
	require.True(t, task.Subtasks[0].Completed)
	require.False(t, task.Completed)
	task = mutate(http.MethodPatch, secondPath, `{"completed":true}`, http.StatusOK)
	require.True(t, task.Completed)
	task = mutate(http.MethodPatch, firstPath, `{"completed":false}`, http.StatusOK)
	require.False(t, task.Completed)
	require.False(t, task.Subtasks[0].Completed)
	task = mutate(http.MethodPut, taskPath, `{"title":"New plan","completed":true}`, http.StatusOK)
	require.True(t, task.Subtasks[0].Completed)
	task = mutate(http.MethodPut, taskPath, `{"title":"New plan","completed":false}`, http.StatusOK)
	require.False(t, task.Completed)
	require.True(t, task.Subtasks[0].Completed)
	require.True(t, task.Subtasks[1].Completed)
	task = mutate(http.MethodPatch, firstPath, `{"title":"Final"}`, http.StatusOK)
	require.False(t, task.Completed)
	require.True(t, task.Subtasks[0].Completed)
	mutate(http.MethodPatch, secondPath, `{"completed":false}`, http.StatusOK)
	task = mutate(http.MethodDelete, secondPath, "", http.StatusOK)
	require.True(t, task.Completed)
	require.Len(t, task.Subtasks, 1)
	require.Equal(t, "Final", task.Subtasks[0].Title)
	require.Equal(t, "New plan", task.Title)
	request(http.MethodDelete, secondPath, "", http.StatusNotFound)
	request(http.MethodPatch, secondPath, `{"completed":false}`, http.StatusNotFound)
	task = mutate(http.MethodDelete, firstPath, "", http.StatusOK)
	require.True(t, task.Completed)
	require.Equal(t, []handler.Subtask{}, task.Subtasks)
	mutate(http.MethodPost, path, `{"title":"Last"}`, http.StatusCreated)
	request(http.MethodDelete, taskPath, "", http.StatusNoContent)
	request(http.MethodPost, path, `{"title":"Missing parent"}`, http.StatusNotFound)
	request(http.MethodDelete, firstPath, "", http.StatusNotFound)
}

func TestInvalidSubtasks(t *testing.T) {
	request := taskRequester(t, &routeStore{t: t})
	path := "/tasks/" + uuid.NewString() + "/subtasks"
	request(http.MethodPost, "/tasks/invalid/subtasks", `{"title":"Title"}`, http.StatusBadRequest)
	request(http.MethodDelete, path+"/invalid", "", http.StatusBadRequest)
	request(http.MethodPatch, path+"/invalid", `{"completed":false}`, http.StatusBadRequest)
	for _, body := range []string{`{}`, `{"title":" "}`, `{"title":null}`, `{"title":"ok","id":"invalid"}`, `{"title":`, `{"completed":"true"}`} {
		request(http.MethodPost, path, body, http.StatusBadRequest)
		request(http.MethodPatch, path+"/"+uuid.NewString(), body, http.StatusBadRequest)
	}
}

func (s *routeStore) ReadTasks(_ context.Context, tasks, lists string, q handler.TaskQuery) (handler.TaskPage, error) {
	if q.Trash {
		require.Equal(s.t, "task_trash", tasks)
		return handler.TaskPage{Tasks: []handler.Task{s.trash}, Total: 1}, nil
	}
	require.Equal(s.t, "tasks", tasks)
	require.Equal(s.t, "task_lists", lists)
	require.Equal(s.t, 50, q.Limit)
	return handler.TaskPage{}, nil
}
