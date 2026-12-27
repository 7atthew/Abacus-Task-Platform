package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const baselineMigration = "migrations/001_init.sql"

// migrate applies any migrations the database has not seen yet, in filename
// order. Everything runs in one transaction, so a failure changes nothing.
func migrate(ctx context.Context, db *pgxpool.Pool) error {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Stops two servers that start together from migrating at once.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(727274)"); err != nil {
			return err
		}

		// Databases created before migrations were tracked already have the
		// first one applied.
		var tracked, hasTasks bool
		err := tx.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL, to_regclass('tasks') IS NOT NULL`).
			Scan(&tracked, &hasTasks)
		if err != nil {
			return err
		}
		if !tracked {
			if _, err := tx.Exec(ctx, "CREATE TABLE schema_migrations (name TEXT PRIMARY KEY)"); err != nil {
				return err
			}
			if hasTasks {
				if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations VALUES ($1)", baselineMigration); err != nil {
					return err
				}
			}
		}

		for _, name := range names {
			var done bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)", name).Scan(&done); err != nil {
				return err
			}
			if done {
				continue
			}
			sql, err := migrationFiles.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations VALUES ($1)", name); err != nil {
				return err
			}
			log.Printf("Applied %s", name)
		}
		return nil
	})
}
