package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type User struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

const passwordRule = "Passwords must be 10 to 200 characters long."

// createFirstUser adds the first account from ADMIN_EMAIL and ADMIN_PASSWORD.
// It does nothing once anyone can log in.
func (s *Server) createFirstUser(ctx context.Context) error {
	var exists bool
	if err := s.db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE password_hash <> '')").Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}

	email, password := strings.TrimSpace(os.Getenv("ADMIN_EMAIL")), os.Getenv("ADMIN_PASSWORD")
	if email == "" || password == "" {
		log.Println("No accounts yet. Set ADMIN_EMAIL and ADMIN_PASSWORD, then restart to create one.")
		return nil
	}
	if !validPassword(password) {
		return fmt.Errorf("ADMIN_PASSWORD: %s", passwordRule)
	}
	name := os.Getenv("ADMIN_NAME")
	if name == "" {
		name = "Admin"
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, "INSERT INTO users (email, full_name, role, password_hash) VALUES ($1, $2, 'EXEC', $3)", email, name, hash)
	if err == nil {
		log.Printf("Created the first account for %s", email)
	}
	return err
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT id, email, full_name, role FROM users ORDER BY full_name")
	if err != nil {
		serverError(w, err)
		return
	}
	users, err := pgx.CollectRows(rows, pgx.RowToStructByPos[User])
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		User
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	u := req.User
	u.Email, u.FullName = strings.TrimSpace(u.Email), strings.TrimSpace(u.FullName)
	addr, err := mail.ParseAddress(u.Email)
	switch {
	case err != nil || addr.Address != u.Email || len(u.Email) > 255:
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	case u.FullName == "" || len([]rune(u.FullName)) > 100:
		writeError(w, http.StatusBadRequest, "Enter a name of up to 100 characters.")
		return
	case u.Role != "EXEC" && u.Role != "LEAD" && u.Role != "OFFICER":
		writeError(w, http.StatusBadRequest, "Choose a valid role.")
		return
	case !validPassword(req.Password):
		writeError(w, http.StatusBadRequest, passwordRule)
		return
	}

	hash, err := hashPassword(req.Password)
	if err != nil {
		serverError(w, err)
		return
	}
	err = s.db.QueryRow(r.Context(), "INSERT INTO users (email, full_name, role, password_hash) VALUES ($1, $2, $3, $4) RETURNING id",
		u.Email, u.FullName, u.Role, hash).Scan(&u.ID)
	if hasCode(err, "23505") {
		writeError(w, http.StatusConflict, "Someone already uses that email address.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Broadcast("USERS_CHANGED", nil)
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == currentSession(r).User.ID {
		writeError(w, http.StatusBadRequest, "You can't remove your own account.")
		return
	}

	// Bump the version of their tasks too, because the assignee is part of the task.
	err := pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), "UPDATE tasks SET assignee_id = NULL, version = version + 1, updated_at = NOW() WHERE assignee_id = $1", id); err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), "DELETE FROM users WHERE id = $1", id)
		if err == nil && tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || hasCode(err, "22P02") {
		writeError(w, http.StatusNotFound, "That member no longer exists.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Disconnect(func(c *client) bool { return c.userID == id })
	s.hub.Broadcast("USERS_CHANGED", nil)
	w.WriteHeader(http.StatusNoContent)
}

// handleResetPassword lets an exec set a new password for someone who is locked out.
func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s.setPassword(w, r, chi.URLParam(r, "id"), req.Password)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	user := currentSession(r).User
	key := strings.ToLower(user.Email)
	if !s.logins.allow(key) {
		writeError(w, http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
		return
	}
	var hash string
	if err := s.db.QueryRow(r.Context(), "SELECT password_hash FROM users WHERE id = $1", user.ID).Scan(&hash); err != nil {
		serverError(w, err)
		return
	}
	if len(req.Current) > maxPasswordLength || !checkPassword(hash, req.Current) {
		writeError(w, http.StatusBadRequest, "Your current password is wrong.")
		return
	}
	s.logins.reset(key)
	s.setPassword(w, r, user.ID, req.New)
}

// setPassword stores a new password and ends the user's other sessions.
func (s *Server) setPassword(w http.ResponseWriter, r *http.Request, userID, password string) {
	if !validPassword(password) {
		writeError(w, http.StatusBadRequest, passwordRule)
		return
	}
	hash, err := hashPassword(password)
	if err != nil {
		serverError(w, err)
		return
	}
	token := currentSession(r).token
	err = pgx.BeginFunc(r.Context(), s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), "UPDATE users SET password_hash = $1 WHERE id = $2", hash, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		_, err = tx.Exec(r.Context(), "DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2", userID, tokenHash(token))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || hasCode(err, "22P02") {
		writeError(w, http.StatusNotFound, "That member no longer exists.")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.hub.Disconnect(func(c *client) bool { return c.userID == userID && c.session != token })
	w.WriteHeader(http.StatusNoContent)
}

func hasCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
