package firestore

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/dhoinka/psychic-journey/internal/handler"
)

func countTasks(ctx context.Context, q firestore.Query) (int64, error) {
	r, err := q.NewAggregationQuery().WithCount("count").Get(ctx)
	if err != nil {
		return 0, err
	}
	n, ok := r.Data()["count"].(int64)
	if !ok {
		return 0, fmt.Errorf("invalid task count")
	}
	return n, nil
}

func (f *Client) ReadTasks(ctx context.Context, tasks, lists string, q handler.TaskQuery) (handler.TaskPage, error) {
	archived := map[string]bool{}
	if q.ListID == "" && !q.Trash {
		docs, err := f.client.Collection(lists).Where("archived", "==", true).Select().Documents(ctx).GetAll()
		if err != nil {
			return handler.TaskPage{}, err
		}
		for _, doc := range docs {
			archived[doc.Ref.ID] = true
		}
	}
	base := f.client.Collection(tasks).Query
	if q.ListID != "" {
		base = base.Where("list_id", "==", q.ListID)
	}
	if q.Priority != "" {
		base = base.Where("priority", "==", q.Priority)
	}
	if q.Search == "" {
		page, err := f.indexedPage(ctx, base, q, archived)
		// Composite indexes can still be building when a revision rolls out.
		if err == nil || status.Code(err) != codes.FailedPrecondition {
			return page, err
		}
	}
	return f.projectedPage(ctx, base, q, archived)
}

// Firestore ordering silently excludes documents missing sort_date. Compare
// index counts until the backfill is complete so old tasks remain visible.
func (f *Client) indexedPage(ctx context.Context, base firestore.Query, q handler.TaskQuery, archived map[string]bool) (handler.TaskPage, error) {
	var page handler.TaskPage
	total, err := countTasks(ctx, base)
	if err != nil {
		return page, err
	}
	indexed, err := countTasks(ctx, base.Where("sort_date", "<=", handler.UndatedSortKey))
	if err != nil {
		return page, err
	}
	if total != indexed {
		return page, status.Error(codes.FailedPrecondition, "task sort backfill incomplete")
	}
	if q.Through != "" {
		base = base.Where("sort_date", "<=", q.Through)
		total, err = countTasks(ctx, base)
		if err != nil {
			return page, err
		}
	}
	page.Total = total
	page.Completed, err = countTasks(ctx, base.Where("completed", "==", true))
	if err != nil {
		return page, err
	}
	// Use inclusion batches for counts. Firestore not-in is limited to ten
	// values and requires ordering by the excluded field before sort_date.
	ids := make([]string, 0, len(archived))
	for id := range archived {
		ids = append(ids, id)
	}
	for group := range slices.Chunk(ids, 30) {
		hidden := base.Where("list_id", "in", group)
		n, err := countTasks(ctx, hidden)
		if err != nil {
			return page, err
		}
		done, err := countTasks(ctx, hidden.Where("completed", "==", true))
		if err != nil {
			return page, err
		}
		page.Total -= n
		page.Completed -= done
	}
	// Separate aggregates can straddle concurrent edits or deletions.
	page.Total = max(0, page.Total)
	page.Completed = min(page.Total, max(0, page.Completed))
	if q.Completed != nil {
		base = base.Where("completed", "==", *q.Completed)
	}
	ordered := base.OrderBy("sort_date", firestore.Asc).OrderBy(firestore.DocumentID, firestore.Asc)
	if q.AfterID != "" {
		ordered = ordered.StartAfter(q.AfterDate, q.AfterID)
	}
	// Without archived lists a single limited query returns the entire page.
	if len(archived) == 0 {
		docs, err := ordered.Limit(q.Limit + 1).Documents(ctx).GetAll()
		if err != nil {
			return page, err
		}
		return decodePage(page, docs)
	}

	// Skip archived rows without transferring their titles or subtask arrays.
	ordered = ordered.Select("sort_date", "list_id")
	refs := make([]*firestore.DocumentRef, 0, q.Limit+1)
	size := max(50, q.Limit+1)
	for {
		docs, err := ordered.Limit(size).Documents(ctx).GetAll()
		if err != nil {
			return page, err
		}
		for _, doc := range docs {
			var task handler.Task
			if err := doc.DataTo(&task); err != nil {
				return page, err
			}
			if !archived[task.ListID] {
				refs = append(refs, doc.Ref)
				if len(refs) > q.Limit {
					break
				}
			}
		}
		if len(docs) < size || len(refs) > q.Limit {
			break
		}
		ordered = ordered.StartAfter(docs[len(docs)-1])
	}
	return f.loadPage(ctx, page, refs)
}

// Firestore has no case-insensitive substring operator. Search lightweight
// fields only and materialize subtasks just for the requested page. This also
// supports old documents during a rolling upgrade.
func (f *Client) projectedPage(ctx context.Context, base firestore.Query, q handler.TaskQuery, archived map[string]bool) (handler.TaskPage, error) {
	var page handler.TaskPage
	iter := base.Select("due_date", "list_id", "title", "completed", "priority").Documents(ctx)
	defer iter.Stop()
	type match struct {
		date string
		ref  *firestore.DocumentRef
	}
	matches := []match{}
	for {
		doc, err := iter.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return page, err
		}
		var task handler.Task
		if err := doc.DataTo(&task); err != nil {
			return page, err
		}
		date := task.DateKey()
		if archived[task.ListID] || (q.Through != "" && date > q.Through) || !strings.Contains(strings.ToLower(task.Title), q.Search) {
			continue
		}
		if q.Priority != "" && task.Priority != q.Priority {
			continue
		}
		page.Total++
		if task.Completed {
			page.Completed++
		}
		if q.Completed != nil && task.Completed != *q.Completed {
			continue
		}
		if date < q.AfterDate || (date == q.AfterDate && doc.Ref.ID <= q.AfterID) {
			continue
		}
		matches = append(matches, match{date, doc.Ref})
	}
	slices.SortFunc(matches, func(a, b match) int { return cmp.Or(cmp.Compare(a.date, b.date), cmp.Compare(a.ref.ID, b.ref.ID)) })
	refs := make([]*firestore.DocumentRef, min(q.Limit+1, len(matches)))
	for i := range refs {
		refs[i] = matches[i].ref
	}
	return f.loadPage(ctx, page, refs)
}

func (f *Client) loadPage(ctx context.Context, page handler.TaskPage, refs []*firestore.DocumentRef) (handler.TaskPage, error) {
	if len(refs) == 0 {
		return page, nil
	}
	docs, err := f.client.GetAll(ctx, refs)
	if err != nil {
		return page, err
	}
	return decodePage(page, docs)
}

func decodePage(page handler.TaskPage, docs []*firestore.DocumentSnapshot) (handler.TaskPage, error) {
	for _, doc := range docs {
		if !doc.Exists() {
			continue
		}
		var task handler.Task
		if err := doc.DataTo(&task); err != nil {
			return page, err
		}
		page.Tasks = append(page.Tasks, task)
	}
	return page, nil
}
