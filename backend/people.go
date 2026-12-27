package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Person is a name that can be put on tasks. It is not an account.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Colour int    `json:"colour"` // 0 to 7, see COLOURS in Avatar.tsx
}

func (s *Server) handleListPeople(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT id, name, colour FROM people ORDER BY lower(name)")
	if err != nil {
		serverError(w, err)
		return
	}
	people, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Person])
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, people)
}

func (s *Server) handleCreatePerson(w http.ResponseWriter, r *http.Request) {
	var p Person
	if !readJSON(w, r, &p) {
		return
	}
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	if p.Name == "" || len([]rune(p.Name)) > 50 || strings.ContainsRune(p.Name, 0) {
		writeError(w, http.StatusBadRequest, "Enter a name of up to 50 characters.")
		return
	}
	// Use the least common colour, so people are easy to tell apart.
	err := s.db.QueryRow(r.Context(), `
		INSERT INTO people (name, colour)
		SELECT $1, colour
		FROM generate_series(0, 7) AS colour LEFT JOIN people USING (colour)
		GROUP BY colour ORDER BY count(people.id), colour LIMIT 1
		RETURNING id, colour`, p.Name).Scan(&p.ID, &p.Colour)
	if hasCode(err, "23505") {
		writeError(w, http.StatusConflict, "That name is already on the list.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Broadcast("PEOPLE_CHANGED", nil)
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleDeletePerson(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	// Bump the version of their tasks too, because who has it is part of the task.
	err := pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `
			UPDATE tasks SET version = version + 1, updated_at = NOW()
			WHERE id IN (SELECT task_id FROM task_assignees WHERE person_id = $1)`, id); err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), "DELETE FROM people WHERE id = $1", id)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || hasCode(err, "22P02") {
		writeError(w, http.StatusNotFound, "That name has already been removed.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Broadcast("PEOPLE_CHANGED", nil)
	w.WriteHeader(http.StatusNoContent)
}

func hasCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
