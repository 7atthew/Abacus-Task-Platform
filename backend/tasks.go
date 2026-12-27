package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type Task struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Priority    string    `json:"priority"`
	AssigneeID  *string   `json:"assignee_id"`
	DueDate     *string   `json:"due_date"` // YYYY-MM-DD
	Version     int       `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const taskColumns = "id, title, description, status, priority, assignee_id, to_char(due_date, 'YYYY-MM-DD'), version, updated_at"

var (
	statuses   = []string{"BACKLOG", "TODO", "IN_PROGRESS", "REVIEW", "DONE"}
	priorities = []string{"LOW", "MEDIUM", "HIGH", "URGENT"}
)

// validate tidies the task and returns a message if something is wrong with it.
func (t *Task) validate() string {
	t.Title = strings.TrimSpace(t.Title)
	t.Description = strings.TrimSpace(t.Description)
	if t.Status == "" {
		t.Status = "BACKLOG"
	}
	if t.Priority == "" {
		t.Priority = "MEDIUM"
	}
	switch {
	case t.Title == "":
		return "Give the task a title."
	case len([]rune(t.Title)) > 255:
		return "Titles can be up to 255 characters."
	case len([]rune(t.Description)) > 5000:
		return "Descriptions can be up to 5,000 characters."
	case strings.ContainsRune(t.Title+t.Description, 0):
		return "The task contains characters that can't be saved."
	case !slices.Contains(statuses, t.Status):
		return "Choose a valid status."
	case !slices.Contains(priorities, t.Priority):
		return "Choose a valid priority."
	}
	if t.DueDate != nil {
		if d, err := time.Parse(time.DateOnly, *t.DueDate); err != nil || d.Year() < 2000 {
			return "Enter a valid due date."
		}
	}
	return ""
}

func (s *Server) queryTask(ctx context.Context, sql string, args ...any) (Task, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return Task{}, err
	}
	return pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Task])
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT "+taskColumns+" FROM tasks")
	if err != nil {
		serverError(w, err)
		return
	}
	tasks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Task])
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var t Task
	if !readJSON(w, r, &t) {
		return
	}
	if msg := t.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	t, err := s.queryTask(r.Context(), `
		INSERT INTO tasks (title, description, status, priority, assignee_id, due_date)
		VALUES ($1, $2, $3, $4, $5, $6::text::date)
		RETURNING `+taskColumns,
		t.Title, t.Description, t.Status, t.Priority, t.AssigneeID, t.DueDate)
	if badAssignee(err) {
		writeError(w, http.StatusBadRequest, "That person is no longer on the list.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Broadcast("TASK_CREATED", t)
	writeJSON(w, http.StatusCreated, t)
}

// handleUpdateTask replaces a task, but only if the caller has seen its latest
// version. Otherwise it returns 409 with the current task.
func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var t Task
	if !readJSON(w, r, &t) {
		return
	}
	if msg := t.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	t, err := s.queryTask(r.Context(), `
		UPDATE tasks
		SET title = $1, description = $2, status = $3, priority = $4, assignee_id = $5,
		    due_date = $6::text::date, version = version + 1, updated_at = NOW()
		WHERE id::text = $7 AND version = $8
		RETURNING `+taskColumns,
		t.Title, t.Description, t.Status, t.Priority, t.AssigneeID, t.DueDate, id, t.Version)
	if badAssignee(err) {
		writeError(w, http.StatusBadRequest, "That person is no longer on the list.")
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		current, err := s.queryTask(r.Context(), "SELECT "+taskColumns+" FROM tasks WHERE id::text = $1", id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "That task has been deleted.")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":   "Someone else just changed this task.",
			"current": current,
		})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Broadcast("TASK_UPDATED", t)
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	tag, err := s.db.Exec(r.Context(), "DELETE FROM tasks WHERE id::text = $1", id)
	if err != nil {
		serverError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "That task has already been deleted.")
		return
	}
	s.hub.Broadcast("TASK_DELETED", map[string]string{"id": id})
	w.WriteHeader(http.StatusNoContent)
}

func badAssignee(err error) bool {
	return hasCode(err, "23503") || hasCode(err, "22P02")
}
