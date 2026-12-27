package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
)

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

func (a *testApp) call(method, path string, body any, out any) int {
	a.t.Helper()
	data, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, a.url+"/api"+path, bytes.NewReader(data))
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

func (a *testApp) person(name string) Person {
	a.t.Helper()
	var p Person
	a.want("add "+name, a.call("POST", "/people", Person{Name: name}, &p), http.StatusCreated)
	return p
}

func (a *testApp) want(what string, got, want int) {
	a.t.Helper()
	if got != want {
		a.t.Errorf("%s: got %d, want %d", what, got, want)
	}
}

func (a *testApp) dial() *websocket.Conn {
	a.t.Helper()
	conn, _, err := websocket.Dial(context.Background(), a.url+"/api/ws", nil)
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

func TestRequestsFromOtherSitesAreRejected(t *testing.T) {
	a := newTestApp(t)

	req, _ := http.NewRequest("POST", a.url+"/api/tasks", strings.NewReader(`{"title":"x"}`))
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
	id := a.person("Tom").ID
	due := "2027-02-14"

	var task Task
	a.want("create", a.call("POST", "/tasks", Task{Title: " Book venue ", AssigneeIDs: []string{id, id}, DueDate: &due}, &task), http.StatusCreated)
	if task.Title != "Book venue" || task.Status != "BACKLOG" || !slices.Equal(task.AssigneeIDs, []string{id}) || *task.DueDate != due {
		t.Errorf("unexpected task: %+v", task)
	}

	stale := task
	task.Status = "DONE"
	a.want("update", a.call("PUT", "/tasks/"+task.ID, task, &task), http.StatusOK)

	stale.Title = "Old edit"
	var conflict struct{ Current Task }
	a.want("stale update", a.call("PUT", "/tasks/"+task.ID, stale, &conflict), http.StatusConflict)
	if conflict.Current.Version != 2 || conflict.Current.Title != "Book venue" {
		t.Errorf("conflict should return the current task, got %+v", conflict.Current)
	}

	task.AssigneeIDs = nil
	a.want("update without assignees field", a.call("PUT", "/tasks/"+task.ID, task, nil), http.StatusBadRequest)
	task.AssigneeIDs = []string{}
	a.want("unassign", a.call("PUT", "/tasks/"+task.ID, task, &task), http.StatusOK)
	if task.AssigneeIDs == nil || len(task.AssigneeIDs) != 0 {
		t.Errorf("want an empty list of assignees, got %#v", task.AssigneeIDs)
	}

	a.want("delete", a.call("DELETE", "/tasks/"+task.ID, nil, nil), http.StatusNoContent)
	a.want("update deleted task", a.call("PUT", "/tasks/"+task.ID, task, nil), http.StatusNotFound)
}

func TestInvalidTasksAreRejected(t *testing.T) {
	a := newTestApp(t)
	badDate, badUser := "2027-02-30", "not-an-id"

	for name, task := range map[string]Task{
		"blank title":  {Title: "   "},
		"long title":   {Title: strings.Repeat("x", 256)},
		"bad status":   {Title: "x", Status: "BANANA"},
		"bad priority": {Title: "x", Priority: "BANANA"},
		"bad date":     {Title: "x", DueDate: &badDate},
		"bad assignee": {Title: "x", AssigneeIDs: []string{badUser}},
	} {
		a.want(name, a.call("POST", "/tasks", task, nil), http.StatusBadRequest)
	}
}

func TestPeople(t *testing.T) {
	a := newTestApp(t)
	tom := a.person("  Tom   Reed ")
	if tom.Name != "Tom Reed" {
		t.Errorf("name should be tidied, got %q", tom.Name)
	}
	aisha := a.person("Aisha")
	if aisha.Colour == tom.Colour {
		t.Error("new people should get an unused colour")
	}
	a.want("repeated name", a.call("POST", "/people", Person{Name: "tom reed"}, nil), http.StatusConflict)
	a.want("blank name", a.call("POST", "/people", Person{Name: "  "}, nil), http.StatusBadRequest)
	a.want("long name", a.call("POST", "/people", Person{Name: strings.Repeat("x", 51)}, nil), http.StatusBadRequest)

	a.call("POST", "/tasks", Task{Title: "x", AssigneeIDs: []string{tom.ID, aisha.ID}}, nil)
	a.want("remove", a.call("DELETE", "/people/"+tom.ID, nil, nil), http.StatusNoContent)
	a.want("remove again", a.call("DELETE", "/people/"+tom.ID, nil, nil), http.StatusNotFound)

	var tasks []Task
	a.call("GET", "/tasks", nil, &tasks)
	if len(tasks) != 1 || !slices.Equal(tasks[0].AssigneeIDs, []string{aisha.ID}) || tasks[0].Version != 2 {
		t.Errorf("task should keep its other assignee, got %+v", tasks)
	}
}

func TestLiveUpdates(t *testing.T) {
	a := newTestApp(t)
	conn := a.dial()
	a.waitForClients(1)

	a.call("POST", "/tasks", Task{Title: "Order hoodies"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "TASK_CREATED") || !strings.Contains(string(data), "Order hoodies") {
		t.Errorf("unexpected message: %s", data)
	}
}

func TestStalledClientDoesNotBlockOthers(t *testing.T) {
	a := newTestApp(t)
	a.dial() // never read from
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

// Boards that used to have accounts keep their tasks, names and assignees.
func TestMigrateBoardWithAccounts(t *testing.T) {
	a := newTestApp(t)
	ctx := context.Background()
	sql := "DROP SCHEMA public CASCADE; CREATE SCHEMA public; CREATE TABLE schema_migrations (name TEXT PRIMARY KEY);"
	for _, name := range []string{baselineMigration, "migrations/002_accounts_and_due_dates.sql"} {
		file, err := migrationFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sql += string(file) + ";INSERT INTO schema_migrations VALUES ('" + name + "');"
	}
	sql += `
		INSERT INTO users (email, full_name) VALUES ('a@example.com', 'Sam'), ('b@example.com', 'sam');
		INSERT INTO tasks (title, assignee_id) SELECT 'Kept', id FROM users WHERE email = 'a@example.com';`
	if _, err := a.s.db.Exec(ctx, sql); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrate(ctx, a.s.db); err != nil {
			t.Fatal(err)
		}
	}
	var people []Person
	var tasks []Task
	a.call("GET", "/people", nil, &people)
	a.call("GET", "/tasks", nil, &tasks)
	if len(people) != 2 || people[0].Colour == people[1].Colour || len(tasks) != 1 || len(tasks[0].AssigneeIDs) != 1 {
		t.Errorf("got people %+v and tasks %+v", people, tasks)
	}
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
