ALTER TABLE users ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

CREATE TABLE sessions (
    token_hash BYTEA PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX sessions_user_id_idx ON sessions (user_id);

UPDATE tasks SET description = '' WHERE description IS NULL;
ALTER TABLE tasks ALTER COLUMN description SET NOT NULL;

-- Deadlines are calendar days, so they should not shift with the time zone.
ALTER TABLE tasks ALTER COLUMN due_date TYPE DATE USING (due_date AT TIME ZONE 'Europe/London')::date;
