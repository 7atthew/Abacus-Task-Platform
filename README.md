# ABACUS Task Platform

A live task board for the committee of ABACUS, a student society at the University of Bristol. Everyone sees the same board, and changes appear on every open screen straight away.

![The task board, with sample tasks](docs/board.png)

## Features

- **Live board:** drag tasks between five columns, on a computer or a phone.
- **Ownership and deadlines:** each task can have several people, a due date and a priority. Late tasks are highlighted, and the next deadlines are listed beside the board.
- **Workload at a glance:** each person has an abacus rod with a bead for every task. Beads slide across when tasks are done, and choosing someone shows only their tasks.
- **Safe shared editing:** if two people edit the same task, the second is shown the latest version instead of overwriting it.
- **Reconnection:** the board says when it has lost its connection, then reconnects and catches up.
- **No accounts:** open the link and start. People are name labels that anyone can add and put on a task.

## How it works

| Part | Built with |
|---|---|
| Frontend | Next.js, TypeScript, Tailwind CSS, dnd-kit |
| Backend | Go, chi, WebSockets |
| Database | PostgreSQL |

The browser loads the board over a JSON API, then listens on a WebSocket for changes. In production the frontend is built to static files, which the Go server serves alongside the API, so there is one app to host.

Some design choices:

- **Version numbers on tasks.** An update only succeeds if it was based on the latest version. Otherwise the API returns `409 Conflict` with the current task.
- **A queue for each connection.** A slow or stalled browser is disconnected instead of delaying everyone else.
- **An open board.** There is no login, which keeps it quick to use, but anyone with the link can view, change and delete everything. Search engines are asked not to list it. Don't put private information on it.

## Run it with Docker

1. Copy `.env.example` to `.env` and set a database password.
2. Run `docker compose up --build`.
3. Open <http://localhost:8080>.

## Develop locally

You need Go 1.27+, Node.js 22+ and Docker. The commands are for PowerShell.

Start the database:

```powershell
docker compose up -d db
```

Start the backend:

```powershell
cd backend
go run .
```

If `.env` sets a different `POSTGRES_PASSWORD`, set `DATABASE_URL` to match. Database migrations run automatically on startup. `backend/seed.sql` has some sample tasks.

Start the frontend in a second terminal, then open <http://localhost:3000>:

```powershell
cd frontend
npm install
npm run dev
```

### Tests

The backend tests need an empty database, because **they wipe it each time**:

```powershell
docker compose exec db createdb -U postgres abacus_test
cd backend
$env:TEST_DATABASE_URL = "postgres://postgres:postgres@localhost:5432/abacus_test?sslmode=disable"
go test .
```

Check the frontend with `npm run lint` and `npm run build`.

## Deploy

Any host that can run a Docker container, supports WebSockets and offers PostgreSQL will work. Use HTTPS, and run a single instance, because live updates are shared in memory.

| Variable | Purpose | Default |
|---|---|---|
| `DATABASE_URL` | PostgreSQL connection string | Local database |
| `PORT` | Port to listen on | `8080` |
| `STATIC_DIR` | Folder with the built frontend. Set in the Docker image | None |
| `ALLOWED_ORIGINS` | Other sites allowed to call the API, separated by commas | `http://localhost:3000` in development |

`GET /healthz` returns `204` when the app and database are up.

## API

| Method | Path | Purpose |
|---|---|---|
| `GET`, `POST` | `/api/tasks` | List or create tasks |
| `PUT`, `DELETE` | `/api/tasks/{id}` | Update or delete a task |
| `GET`, `POST` | `/api/people` | List or add names |
| `DELETE` | `/api/people/{id}` | Remove a name from the list and from their tasks |
| `GET` | `/api/ws` | Live updates over WebSocket |
