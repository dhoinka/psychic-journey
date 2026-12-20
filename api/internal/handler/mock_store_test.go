package handler_test

import (
	"context"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func newMockStore() *mockStore {
	return &mockStore{
		createDocumentFn: func(context.Context, string, string, any) error { return nil },
		getDocumentFn:    func(context.Context, string, string, any) error { return nil },
		updateDocumentFn: func(context.Context, string, string, map[string]any) error { return nil },
		moveTaskFn:       func(context.Context, string, string, string) error { return nil },
	}
}

type mockStore struct {
	deleteTrashedTaskFn func(context.Context, string, string) error
	emptyTrashFn        func(context.Context, string) error
	readTasksFn         func(context.Context, string, string, handler.TaskQuery) (handler.TaskPage, error)
	mutateTaskFn        func(context.Context, string, string, func(*handler.Task) error) (handler.Task, error)
	listDocumentsFn     func(context.Context, string, any) error
	createDocumentFn    func(context.Context, string, string, any) error
	getDocumentFn       func(context.Context, string, string, any) error
	updateDocumentFn    func(context.Context, string, string, map[string]any) error
	moveTaskFn          func(context.Context, string, string, string) error
}

func (m *mockStore) CreateDocument(ctx context.Context, collection, docID string, data any) error {
	return m.createDocumentFn(ctx, collection, docID, data)
}

func (m *mockStore) GetDocument(ctx context.Context, collection, docID string, destination any) error {
	return m.getDocumentFn(ctx, collection, docID, destination)
}

func (m *mockStore) UpdateDocument(ctx context.Context, collection, docID string, fields map[string]any) error {
	return m.updateDocumentFn(ctx, collection, docID, fields)
}

func (m *mockStore) MoveTask(ctx context.Context, from, to, docID string) error {
	return m.moveTaskFn(ctx, from, to, docID)
}

type mockTaskCreator struct {
	createTaskFn func(context.Context, any) error
}

func newMockTaskCreator() *mockTaskCreator {
	return &mockTaskCreator{
		createTaskFn: func(context.Context, any) error { return nil },
	}
}

func (m *mockTaskCreator) CreateTask(ctx context.Context, payload any) error {
	return m.createTaskFn(ctx, payload)
}

func (m *mockStore) MutateTask(ctx context.Context, collection, id string, change func(*handler.Task) error) (handler.Task, error) {
	return m.mutateTaskFn(ctx, collection, id, change)
}

func (m *mockStore) ListDocuments(ctx context.Context, collection string, destination any) error {
	return m.listDocumentsFn(ctx, collection, destination)
}

func (m *mockStore) ReadTasks(ctx context.Context, tasks, lists string, q handler.TaskQuery) (handler.TaskPage, error) {
	return m.readTasksFn(ctx, tasks, lists, q)
}

func (m *mockStore) DeleteTrashedTask(ctx context.Context, collection, id string) error {
	return m.deleteTrashedTaskFn(ctx, collection, id)
}
func (m *mockStore) EmptyTrash(ctx context.Context, collection string) error {
	return m.emptyTrashFn(ctx, collection)
}
