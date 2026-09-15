package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Task struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Priority    string    `json:"priority"`
	AssigneeID  *string   `json:"assignee_id"`
	Version     int       `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Server struct {
	db  *pgxpool.Pool
	hub *Hub
}

func main() {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/abacus?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Unable to connect to database: %v", err)
	}
	defer pool.Close()

	s := &Server{
		db:  pool,
		hub: NewHub(),
	}

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"http://localhost:3000"},
		AllowedMethods: []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type"},
	}))

	r.Get("/tasks", s.handleGetTasks)
	r.Post("/tasks", s.handleCreateTask) // <-- Add this line
	r.Patch("/tasks/{id}/status", s.handleUpdateTaskStatus)
	r.Get("/ws", s.handleWebSocket)

	log.Println("Go server running on :8080")
	http.ListenAndServe(":8080", r)
}

func (s *Server) handleGetTasks(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.Query(r.Context(), "SELECT id, title, description, status, priority, assignee_id, version, updated_at FROM tasks ORDER BY updated_at DESC")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	tasks := []Task{}
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.AssigneeID, &t.Version, &t.UpdatedAt); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tasks = append(tasks, t)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tasks)
}

func (s *Server) handleUpdateTaskStatus(w http.ResponseWriter, r *http.Request) {
	taskID := chi.URLParam(r, "id")
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	// Update and increment version for optimistic locking
	var t Task
	query := `UPDATE tasks 
              SET status = $1, version = version + 1, updated_at = NOW() 
              WHERE id = $2 
              RETURNING id, title, description, status, priority, assignee_id, version, updated_at`

	err := s.db.QueryRow(r.Context(), query, req.Status, taskID).
		Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.AssigneeID, &t.Version, &t.UpdatedAt)
	if err != nil {
		http.Error(w, "task update failed", http.StatusInternalServerError)
		return
	}

	// Broadcast update to all connected committee members
	s.hub.Broadcast(context.Background(), map[string]any{
		"event": "TASK_UPDATED",
		"data":  t,
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(t)
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: []string{"localhost:3000"},
	})
	if err != nil {
		log.Printf("WS accept error: %v", err)
		return
	}
	defer conn.CloseNow()

	s.hub.Register(conn)
	defer s.hub.Unregister(conn)

	// Keep connection alive until client disconnects
	for {
		_, _, err := conn.Read(r.Context())
		if err != nil {
			break
		}
	}
}
func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Priority    string `json:"priority"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Title == "" {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.Priority == "" {
		req.Priority = "MEDIUM"
	}

	var t Task
	query := `INSERT INTO tasks (title, description, status, priority)
              VALUES ($1, $2, 'BACKLOG', $3)
              RETURNING id, title, description, status, priority, assignee_id, version, updated_at`

	err := s.db.QueryRow(r.Context(), query, req.Title, req.Description, req.Priority).
		Scan(&t.ID, &t.Title, &t.Description, &t.Status, &t.Priority, &t.AssigneeID, &t.Version, &t.UpdatedAt)
	if err != nil {
		http.Error(w, "failed to create task", http.StatusInternalServerError)
		return
	}

	// Broadcast task creation to all live clients
	s.hub.Broadcast(context.Background(), map[string]any{
		"event": "TASK_CREATED",
		"data":  t,
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(t)
}
