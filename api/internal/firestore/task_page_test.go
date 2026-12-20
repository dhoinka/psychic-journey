package firestore

import (
	"fmt"
	"os"
	"testing"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func TestTaskPages(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-pagination")
	require.NoError(t, err)
	defer db.Close()
	f := &Client{client: db}
	prefix := uuid.NewString()
	tasks, lists := prefix+"-tasks", prefix+"-lists"
	_, err = db.Collection(lists).Doc("old").Create(ctx, map[string]any{"archived": true})
	require.NoError(t, err)
	date := "2026-04-02"
	items := []handler.Task{
		{ID: "a", Title: "Test one", DueDate: &date, ListID: "old"},
		{ID: "b", Title: "Test two", DueDate: &date, Completed: true},
		{ID: "c", Title: "Test three", DueDate: &date, ListID: "active"},
		{ID: "d", Title: "Other"},
	}
	for _, task := range items {
		task.SortDate = task.DateKey()
		_, err = db.Collection(tasks).Doc(task.ID).Create(ctx, task)
		require.NoError(t, err)
	}
	check := func(q handler.TaskQuery, total, done int64, ids ...string) {
		t.Helper()
		page, err := f.ReadTasks(ctx, tasks, lists, q)
		require.NoError(t, err)
		require.Equal(t, total, page.Total)
		require.Equal(t, done, page.Completed)
		require.Len(t, page.Tasks, len(ids))
		for i, id := range ids {
			require.Equal(t, id, page.Tasks[i].ID)
		}
	}
	check(handler.TaskQuery{Limit: 1}, 3, 1, "b", "c")
	check(handler.TaskQuery{Limit: 1, AfterDate: date, AfterID: "b"}, 3, 1, "c", "d")
	check(handler.TaskQuery{Limit: 1, AfterDate: date, AfterID: "c"}, 3, 1, "d")
	open := false
	check(handler.TaskQuery{Limit: 3, Through: date, Completed: &open}, 2, 1, "c")
	check(handler.TaskQuery{Limit: 3, ListID: "old"}, 1, 0, "a")
	check(handler.TaskQuery{Limit: 3, Search: "test", Completed: &open}, 2, 1, "c")
	trash := prefix + "-trash"
	require.NoError(t, f.MoveTask(ctx, tasks, trash, "a"))
	require.NoError(t, f.MoveTask(ctx, tasks, trash, "b"))
	check(handler.TaskQuery{Limit: 3}, 2, 0, "c", "d")
	deleted, err := f.ReadTasks(ctx, trash, lists, handler.TaskQuery{Limit: 3, Trash: true})
	require.NoError(t, err)
	require.Len(t, deleted.Tasks, 2)
	require.Equal(t, "old", deleted.Tasks[0].ListID)
	require.True(t, deleted.Tasks[1].Completed)
	require.NoError(t, f.MoveTask(ctx, trash, tasks, "a"))
	require.NoError(t, f.MoveTask(ctx, trash, tasks, "b"))
	check(handler.TaskQuery{Limit: 3}, 3, 1, "b", "c", "d")
	// Crossing a batch of archived items must still fill a short page.
	for i := range 51 {
		task := handler.Task{ID: fmt.Sprintf("a%02d", i), ListID: "old", DueDate: &date, SortDate: date}
		_, err = db.Collection(tasks).Doc(task.ID).Create(ctx, task)
		require.NoError(t, err)
	}
	check(handler.TaskQuery{Limit: 1}, 3, 1, "b", "c")

	// Legacy tasks missing sort_date must remain visible during rollout.
	_, err = db.Collection(tasks).Doc("e").Create(ctx, map[string]any{"id": "e", "completed": false})
	require.NoError(t, err)
	check(handler.TaskQuery{Limit: 3, AfterDate: handler.UndatedSortKey, AfterID: "d"}, 4, 1, "e")
}

func TestEmptyTrash(t *testing.T) {
	if os.Getenv("FIRESTORE_EMULATOR_HOST") == "" {
		t.Skip("requires Firestore emulator")
	}
	ctx := t.Context()
	db, err := firestore.NewClient(ctx, "demo-pagination")
	require.NoError(t, err)
	defer db.Close()
	f := &Client{client: db}
	tasks := uuid.NewString()
	trash := tasks + "-trash"
	batch := db.Batch()
	for i := range 105 {
		id := fmt.Sprint(i)
		batch.Create(db.Collection(trash).Doc(id), handler.Task{ID: id})
	}
	_, err = batch.Commit(ctx)
	require.NoError(t, err)
	require.NoError(t, f.MoveTask(ctx, trash, tasks, "0"))
	require.NoError(t, f.DeleteTrashedTask(ctx, trash, "0"))
	require.NoError(t, f.DeleteTrashedTask(ctx, trash, "1"))
	remaining, err := db.Collection(trash).Documents(ctx).GetAll()
	require.NoError(t, err)
	require.Len(t, remaining, 103)
	require.NoError(t, f.EmptyTrash(ctx, trash))
	remaining, err = db.Collection(trash).Documents(ctx).GetAll()
	require.NoError(t, err)
	require.Empty(t, remaining)
	_, err = db.Collection(tasks).Doc("0").Get(ctx)
	require.NoError(t, err)
}
