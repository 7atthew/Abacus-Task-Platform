package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testPassword = "correct horse"

type testApp struct {
	t   *testing.T
	s   *Server
	url string
}

// newTestApp needs TEST_DATABASE_URL to point at a database it can wipe.
func newTestApp(t *testing.T) *testApp {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public"); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := s.routes("")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return &testApp{t, s, srv.URL}
}

func (a *testApp) call(cookie, method, path string, body any, out any) int {
	a.t.Helper()
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, a.url+"/api"+path, bytes.NewReader(data))
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			a.t.Fatal(err)
		}
	}
	return res.StatusCode
}

// member creates an account and returns its id and a logged-in cookie.
func (a *testApp) member(email, role string) (id, cookie string) {
	a.t.Helper()
	hash, err := hashPassword(testPassword)
	if err != nil {
		a.t.Fatal(err)
	}
	err = a.s.db.QueryRow(context.Background(),
		"INSERT INTO users (email, full_name, role, password_hash) VALUES ($1, $1, $2, $3) RETURNING id", email, role, hash).Scan(&id)
	if err != nil {
		a.t.Fatal(err)
	}
	return id, a.login(email)
}

func (a *testApp) login(email string) string {
	a.t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": testPassword})
	res, err := http.Post(a.url+"/api/login", "application/json", bytes.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		a.t.Fatalf("login: got %d", res.StatusCode)
	}
	c := res.Cookies()[0]
	return c.Name + "=" + c.Value
}

func (a *testApp) want(what string, got, want int) {
	a.t.Helper()
	if got != want {
		a.t.Errorf("%s: got %d, want %d", what, got, want)
	}
}

func (a *testApp) dial(cookie string) *websocket.Conn {
	a.t.Helper()
	conn, _, err := websocket.Dial(context.Background(), a.url+"/api/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {cookie}}})
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func (a *testApp) waitForClients(n int) {
	a.t.Helper()
	for range 100 {
		a.s.hub.mu.Lock()
		got := len(a.s.hub.clients)
		a.s.hub.mu.Unlock()
		if got == n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.t.Fatalf("never reached %d connected clients", n)
}

func TestLoginIsRequired(t *testing.T) {
	a := newTestApp(t)
	a.member("exec@example.com", "EXEC")

	for _, path := range []string{"/me", "/tasks", "/users", "/ws"} {
		a.want("GET "+path, a.call("", "GET", path, nil, nil), http.StatusUnauthorized)
	}
	bad := map[string]string{"email": "exec@example.com", "password": "wrong password"}
	for range maxLoginFailures {
		a.want("wrong password", a.call("", "POST", "/login", bad, nil), http.StatusUnauthorized)
	}
	a.want("after too many attempts", a.call("", "POST", "/login", bad, nil), http.StatusTooManyRequests)
}

func TestRequestsFromOtherSitesAreRejected(t *testing.T) {
	a := newTestApp(t)
	_, cookie := a.member("exec@example.com", "EXEC")

	req, _ := http.NewRequest("POST", a.url+"/api/tasks", strings.NewReader(`{"title":"x"}`))
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Origin", "https://evil.example")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	a.want("cross-site create", res.StatusCode, http.StatusForbidden)
}

func TestTaskLifecycle(t *testing.T) {
	a := newTestApp(t)
	id, cookie := a.member("lead@example.com", "LEAD")
	due := "2027-02-14"

	var task Task
	a.want("create", a.call(cookie, "POST", "/tasks", Task{Title: " Book venue ", AssigneeID: &id, DueDate: &due}, &task), http.StatusCreated)
	if task.Title != "Book venue" || task.Status != "BACKLOG" || *task.AssigneeID != id || *task.DueDate != due {
		t.Errorf("unexpected task: %+v", task)
	}

	stale := task
	task.Status = "DONE"
	a.want("update", a.call(cookie, "PUT", "/tasks/"+task.ID, task, &task), http.StatusOK)

	stale.Title = "Old edit"
	var conflict struct{ Current Task }
	a.want("stale update", a.call(cookie, "PUT", "/tasks/"+task.ID, stale, &conflict), http.StatusConflict)
	if conflict.Current.Version != 2 || conflict.Current.Title != "Book venue" {
		t.Errorf("conflict should return the current task, got %+v", conflict.Current)
	}

	a.want("delete", a.call(cookie, "DELETE", "/tasks/"+task.ID, nil, nil), http.StatusNoContent)
	a.want("update deleted task", a.call(cookie, "PUT", "/tasks/"+task.ID, task, nil), http.StatusNotFound)
}

func TestInvalidTasksAreRejected(t *testing.T) {
	a := newTestApp(t)
	_, cookie := a.member("lead@example.com", "LEAD")
	badDate, badUser := "2027-02-30", "not-an-id"

	for name, task := range map[string]Task{
		"blank title":  {Title: "   "},
		"long title":   {Title: strings.Repeat("x", 256)},
		"bad status":   {Title: "x", Status: "BANANA"},
		"bad priority": {Title: "x", Priority: "BANANA"},
		"bad date":     {Title: "x", DueDate: &badDate},
		"bad assignee": {Title: "x", AssigneeID: &badUser},
	} {
		a.want(name, a.call(cookie, "POST", "/tasks", task, nil), http.StatusBadRequest)
	}
}

func TestRoles(t *testing.T) {
	a := newTestApp(t)
	execID, exec := a.member("exec@example.com", "EXEC")
	officerID, officer := a.member("officer@example.com", "OFFICER")

	var task Task
	a.want("officer creates task", a.call(officer, "POST", "/tasks", Task{Title: "x", AssigneeID: &officerID}, &task), http.StatusCreated)
	a.want("officer deletes task", a.call(officer, "DELETE", "/tasks/"+task.ID, nil, nil), http.StatusForbidden)
	a.want("officer removes member", a.call(officer, "DELETE", "/users/"+execID, nil, nil), http.StatusForbidden)
	a.want("officer resets password", a.call(officer, "POST", "/users/"+execID+"/password", nil, nil), http.StatusForbidden)

	newMember := map[string]string{"email": "EXEC@example.com", "full_name": "Copy", "role": "LEAD", "password": testPassword}
	a.want("officer adds member", a.call(officer, "POST", "/users", newMember, nil), http.StatusForbidden)
	a.want("duplicate email", a.call(exec, "POST", "/users", newMember, nil), http.StatusConflict)
	newMember["email"] = "lead@example.com"
	a.want("exec adds member", a.call(exec, "POST", "/users", newMember, nil), http.StatusCreated)

	a.want("exec removes self", a.call(exec, "DELETE", "/users/"+execID, nil, nil), http.StatusBadRequest)
	a.want("exec removes officer", a.call(exec, "DELETE", "/users/"+officerID, nil, nil), http.StatusNoContent)
	a.want("removed member", a.call(officer, "GET", "/me", nil, nil), http.StatusUnauthorized)

	var tasks []Task
	a.call(exec, "GET", "/tasks", nil, &tasks)
	if len(tasks) != 1 || tasks[0].AssigneeID != nil {
		t.Errorf("task should be kept without an assignee, got %+v", tasks)
	}
}

func TestChangingPasswordEndsOtherSessions(t *testing.T) {
	a := newTestApp(t)
	_, here := a.member("exec@example.com", "EXEC")
	elsewhere := a.login("exec@example.com")

	a.want("wrong current password", a.call(here, "POST", "/me/password", map[string]string{"current": "nope", "new": "a new password"}, nil), http.StatusBadRequest)
	a.want("change", a.call(here, "POST", "/me/password", map[string]string{"current": testPassword, "new": "a new password"}, nil), http.StatusNoContent)
	a.want("this session", a.call(here, "GET", "/me", nil, nil), http.StatusOK)
	a.want("other session", a.call(elsewhere, "GET", "/me", nil, nil), http.StatusUnauthorized)
}

func TestLiveUpdates(t *testing.T) {
	a := newTestApp(t)
	_, cookie := a.member("lead@example.com", "LEAD")
	conn := a.dial(cookie)
	a.waitForClients(1)

	a.call(cookie, "POST", "/tasks", Task{Title: "Order hoodies"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "TASK_CREATED") || !strings.Contains(string(data), "Order hoodies") {
		t.Errorf("unexpected message: %s", data)
	}

	a.call(cookie, "POST", "/logout", nil, nil)
	if _, _, err := conn.Read(ctx); err == nil {
		t.Error("logging out should close the connection")
	}
}

func TestStalledClientDoesNotBlockOthers(t *testing.T) {
	a := newTestApp(t)
	_, cookie := a.member("lead@example.com", "LEAD")
	a.dial(cookie) // never read from
	a.waitForClients(1)

	payload := strings.Repeat("x", 1<<20)
	start := time.Now()
	for range clientBuffer * 3 {
		a.s.hub.Broadcast("TEST", payload)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("broadcasting took %v", took)
	}
	a.waitForClients(0)
}

func TestMigrateExistingDatabase(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	first, _ := migrationFiles.ReadFile(baselineMigration)
	_, err := a.s.db.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"+string(first)+
		"; INSERT INTO tasks (title, description) VALUES ('Kept', NULL)")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrate(ctx, a.s.db); err != nil {
			t.Fatal(err)
		}
	}
	var title string
	if err := a.s.db.QueryRow(ctx, "SELECT title FROM tasks WHERE description = ''").Scan(&title); err != nil || title != "Kept" {
		t.Errorf("existing task lost: %q %v", title, err)
	}
}
