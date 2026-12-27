package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	db          *pgxpool.Pool
	hub         *Hub
	logins      *loginLimiter
	origins     []string // other sites allowed to call the API
	originHosts []string
	dummyHash   string
}

func NewServer(db *pgxpool.Pool, origins []string) (*Server, error) {
	hash, err := hashPassword("not a real password")
	if err != nil {
		return nil, err
	}
	s := &Server{db: db, hub: NewHub(), logins: newLoginLimiter(), origins: origins, dummyHash: hash}
	for _, origin := range origins {
		u, err := url.Parse(origin)
		if err != nil {
			return nil, err
		}
		s.originHosts = append(s.originHosts, u.Host)
	}
	return s, nil
}

func (s *Server) routes(staticDir string) (http.Handler, error) {
	// Rejects changes sent from other websites using a member's cookie.
	csrf := http.NewCrossOriginProtection()
	for _, origin := range s.origins {
		if err := csrf.AddTrustedOrigin(origin); err != nil {
			return nil, err
		}
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)
	if len(s.origins) > 0 {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   s.origins,
			AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE"},
			AllowedHeaders:   []string{"Content-Type"},
			AllowCredentials: true,
		}))
	}
	r.Use(csrf.Handler)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.Ping(r.Context()); err != nil {
			serverError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	r.Route("/api", func(r chi.Router) {
		r.Post("/login", s.handleLogin)

		r.Group(func(r chi.Router) {
			r.Use(s.requireLogin)
			r.Get("/me", s.handleMe)
			r.Post("/me/password", s.handleChangePassword)
			r.Post("/logout", s.handleLogout)
			r.Get("/ws", s.handleWebSocket)
			r.Get("/users", s.handleListUsers)
			r.Get("/tasks", s.handleListTasks)
			r.Post("/tasks", s.handleCreateTask)
			r.Put("/tasks/{id}", s.handleUpdateTask)
			r.With(requireRole("EXEC", "LEAD")).Delete("/tasks/{id}", s.handleDeleteTask)

			r.Group(func(r chi.Router) {
				r.Use(requireRole("EXEC"))
				r.Post("/users", s.handleCreateUser)
				r.Delete("/users/{id}", s.handleDeleteUser)
				r.Post("/users/{id}/password", s.handleResetPassword)
			})
		})
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "Not found.")
		})
	})

	if staticDir != "" {
		r.Handle("/*", http.FileServer(http.Dir(staticDir)))
	}
	return r, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Defaults suit local development. STATIC_DIR is only set when the server
	// also serves the built frontend, and then no other origin is needed.
	staticDir := os.Getenv("STATIC_DIR")
	origins := []string{"http://localhost:3000"}
	if staticDir != "" {
		origins = nil
	}
	if v := os.Getenv("ALLOWED_ORIGINS"); v != "" {
		origins = strings.Split(v, ",")
	}

	db, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/abacus?sslmode=disable"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrate(ctx, db); err != nil {
		return err
	}

	s, err := NewServer(db, origins)
	if err != nil {
		return err
	}
	if err := s.createFirstUser(ctx); err != nil {
		return err
	}
	handler, err := s.routes(staticDir)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Printf("Listening on %s", srv.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	s.hub.Disconnect(func(*client) bool { return true })
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(dst)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeError(w, http.StatusRequestEntityTooLarge, "That's too much text to save.")
		return false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "The request wasn't valid.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("request failed: %v", err)
	writeError(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
}
