package handler

import (
	"context"
)

// Store is the persistence interface used by handlers.
// *firestore.Client satisfies this interface.
type Store interface {
	TaskPager
	DeleteTrashedTask(ctx context.Context, collection, id string) error
	EmptyTrash(ctx context.Context, collection string) error
	// MutateTask may retry the callback with a fresh snapshot after a conflict.
	MutateTask(ctx context.Context, collection, docID string, change func(*Task) error) (Task, error)
	ListDocuments(ctx context.Context, collection string, destination any) error
	CreateDocument(ctx context.Context, collection string, docID string, data any) error
	GetDocument(ctx context.Context, collection string, docID string, destination any) error
	UpdateDocument(ctx context.Context, collection string, docID string, fields map[string]any) error
	MoveTask(ctx context.Context, from, to, docID string) error
}
