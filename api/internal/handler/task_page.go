package handler

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
)

// UndatedSortKey sorts after every valid YYYY-MM-DD, including 9999-12-31.
const UndatedSortKey = "9999-12-32"

func (t Task) DateKey() string {
	if t.DueDate == nil || *t.DueDate == "" {
		return UndatedSortKey
	}
	return *t.DueDate
}

type TaskQuery struct {
	Trash              bool
	Limit              int
	ListID             string
	Completed          *bool
	Priority           string
	Through            string
	Search             string
	AfterDate, AfterID string
}

type TaskPage struct {
	Tasks      []Task `json:"tasks"`
	NextCursor string `json:"next_cursor"`
	Total      int64  `json:"total"`
	Completed  int64  `json:"completed"`
}

type TaskPager interface {
	// ReadTasks returns up to Limit+1 tasks. Counts ignore cursor and completion filter.
	ReadTasks(ctx context.Context, tasks, lists string, query TaskQuery) (TaskPage, error)
}

func (h *TaskHandler) listPage(c *echo.Context) error {
	q, err := parseTaskQuery(c.Request().URL.RawQuery)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	collection := taskCollectionName
	if q.Trash {
		collection = trashCollectionName
	}
	page, err := h.store.ReadTasks(ctx, collection, listCollectionName, q)
	if err != nil {
		return taskStoreError(ctx, err)
	}
	if len(page.Tasks) > q.Limit {
		page.Tasks = page.Tasks[:q.Limit]
		last := page.Tasks[q.Limit-1]
		page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(last.DateKey() + last.ID))
	}
	if page.Tasks == nil {
		page.Tasks = []Task{}
	}
	for i := range page.Tasks {
		page.Tasks[i].normalizeSubtasks()
	}
	return c.JSON(http.StatusOK, page)
}

func validDate(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Year() > 0
}

func parseTaskQuery(raw string) (TaskQuery, error) {
	q := TaskQuery{Limit: 50}
	invalid := echo.NewHTTPError(http.StatusBadRequest, "invalid task query")
	values, err := url.ParseQuery(raw)
	if err != nil {
		return q, invalid
	}
	for name, items := range values {
		if len(items) != 1 {
			return q, invalid
		}
		value := items[0]
		switch name {
		case "trash":
			if value != "true" {
				return q, invalid
			}
			q.Trash = true
		case "limit":
			q.Limit, err = strconv.Atoi(value)
			if err != nil || q.Limit < 1 || q.Limit > 100 {
				return q, invalid
			}
		case "list_id":
			if !validUUID(value) {
				return q, invalid
			}
			q.ListID = value
		case "scheduled", "completed":
			if value != "true" && value != "false" {
				return q, invalid
			}
			b := value == "true"
			if name == "completed" {
				q.Completed = &b
			}
		case "due_before":
			if !validDate(value) {
				return q, invalid
			}
			q.Through = value
		case "q":
			q.Search = strings.ToLower(strings.TrimSpace(value))
		case "priority":
			if !validPriorities[value] {
				return q, invalid
			}
			q.Priority = value
		case "cursor":
			key, err := base64.RawURLEncoding.DecodeString(value)
			if err != nil || len(key) != 46 {
				return q, invalid
			}
			q.AfterDate, q.AfterID = string(key[:10]), string(key[10:])
			if (q.AfterDate != UndatedSortKey && !validDate(q.AfterDate)) || !validUUID(q.AfterID) {
				return q, invalid
			}
		default:
			return q, invalid
		}
	}
	if values.Get("scheduled") == "true" && q.Through == "" {
		q.Through = "9999-12-31"
	}
	return q, nil
}
