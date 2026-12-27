package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	sessionCookie     = "abacus_session"
	sessionLength     = 30 * 24 * time.Hour
	hashIterations    = 600_000
	minPasswordLength = 10
	maxPasswordLength = 200

	maxLoginFailures = 10
	loginWindow      = 15 * time.Minute
)

type Session struct {
	User  User
	token string
}

type sessionKey struct{}

func currentSession(r *http.Request) Session {
	return r.Context().Value(sessionKey{}).(Session)
}

// Passwords are stored as "iterations$salt$key" using PBKDF2-SHA256.
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, err := pbkdf2.Key(sha256.New, password, salt, hashIterations, 32)
	if err != nil {
		return "", err
	}
	enc := base64.RawStdEncoding
	return fmt.Sprintf("%d$%s$%s", hashIterations, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

func checkPassword(hash, password string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 3 {
		return false
	}
	var iterations int
	if _, err := fmt.Sscanf(parts[0], "%d", &iterations); err != nil {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err1 := enc.DecodeString(parts[1])
	want, err2 := enc.DecodeString(parts[2])
	if err1 != nil || err2 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

func validPassword(password string) bool {
	return len(password) >= minPasswordLength && len(password) <= maxPasswordLength
}

// Only a hash of the token is stored, so a leaked database has no usable sessions.
func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (s *Server) findSession(ctx context.Context, token string) (Session, error) {
	session := Session{token: token}
	u := &session.User
	err := s.db.QueryRow(ctx, `
		SELECT u.id, u.email, u.full_name, u.role
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > NOW()`, tokenHash(token)).
		Scan(&u.ID, &u.Email, &u.FullName, &u.Role)
	return session, err
}

func (s *Server) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Please log in.")
			return
		}
		session, err := s.findSession(r.Context(), cookie.Value)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "Please log in.")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey{}, session)))
	})
}

func requireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := currentSession(r).User.Role
			for _, allowed := range roles {
				if role == allowed {
					next.ServeHTTP(w, r)
					return
				}
			}
			writeError(w, http.StatusForbidden, "You don't have permission to do that.")
		})
	}
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !s.logins.allow(email) {
		writeError(w, http.StatusTooManyRequests, "Too many attempts. Try again in 15 minutes.")
		return
	}

	var u User
	var hash string
	err := s.db.QueryRow(r.Context(), "SELECT id, email, full_name, role, password_hash FROM users WHERE lower(email) = $1", email).
		Scan(&u.ID, &u.Email, &u.FullName, &u.Role, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		serverError(w, err)
		return
	}
	if hash == "" {
		// Take as long as a real check, so timing does not reveal who has an account.
		hash = s.dummyHash
	}
	if len(req.Password) > maxPasswordLength || !checkPassword(hash, req.Password) || u.ID == "" {
		writeError(w, http.StatusUnauthorized, "Wrong email or password.")
		return
	}
	s.logins.reset(email)

	token := rand.Text()
	_, err = s.db.Exec(r.Context(), "INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)",
		tokenHash(token), u.ID, time.Now().Add(sessionLength))
	if err != nil {
		serverError(w, err)
		return
	}
	if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE expires_at < NOW()"); err != nil {
		log.Printf("clear expired sessions: %v", err)
	}
	setSessionCookie(w, r, token, int(sessionLength.Seconds()))
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := currentSession(r).token
	if _, err := s.db.Exec(r.Context(), "DELETE FROM sessions WHERE token_hash = $1", tokenHash(token)); err != nil {
		serverError(w, err)
		return
	}
	s.hub.Disconnect(func(c *client) bool { return c.session == token })
	setSessionCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentSession(r).User)
}

// loginLimiter limits password guesses against each email address.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string]loginAttempts
}

type loginAttempts struct {
	count   int
	expires time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string]loginAttempts)}
}

func (l *loginLimiter) allow(email string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	for key, a := range l.attempts {
		if now.After(a.expires) {
			delete(l.attempts, key)
		}
	}
	a := l.attempts[email]
	if a.count >= maxLoginFailures {
		return false
	}
	if a.count == 0 {
		a.expires = now.Add(loginWindow)
	}
	a.count++
	l.attempts[email] = a
	return true
}

func (l *loginLimiter) reset(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, email)
}
