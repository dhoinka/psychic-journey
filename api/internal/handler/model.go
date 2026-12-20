package handler

import "time"

type Subtask struct {
	ID        string `json:"id" firestore:"id"`
	Title     string `json:"title" firestore:"title"`
	Completed bool   `json:"completed" firestore:"completed"`
}

type Task struct {
	SortDate  string    `json:"-" firestore:"sort_date"`
	Subtasks  []Subtask `json:"subtasks" firestore:"subtasks"`
	ID        string    `json:"id" firestore:"id"`
	ListID    string    `json:"list_id" firestore:"list_id"`
	Title     string    `json:"title" firestore:"title"`
	Completed bool      `json:"completed" firestore:"completed"`
	DueDate   *string   `json:"due_date,omitempty" firestore:"due_date,omitempty"`
	CreatedAt time.Time `json:"created_at,omitzero" firestore:"created_at"`
	UpdatedAt time.Time `json:"updated_at,omitzero" firestore:"updated_at"`
}

type taskInput struct {
	ListID    *string `json:"list_id"`
	Title     string  `json:"title"`
	Completed *bool   `json:"completed"`
	DueDate   *string `json:"due_date"`
}

type TaskList struct {
	ID       string `json:"id" firestore:"id"`
	Name     string `json:"name" firestore:"name"`
	Archived bool   `json:"archived" firestore:"archived"`
}
