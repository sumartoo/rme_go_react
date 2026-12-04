package db

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"path"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// ActorFunc returns the id of the signed-in user a context belongs to, or "".
type ActorFunc func(ctx context.Context) string

// actorKey is where a connection remembers the app.user_id it was last given.
const actorKey = "app.user_id"

// setActor tells the database on whose behalf a connection is about to be used,
// for the change log triggers (070_data_change_logs.sql). It must also clear
// the previous user, or their name would end up on someone else's change.
func setActor(actor ActorFunc) func(context.Context, *pgx.Conn) (bool, error) {
	return func(ctx context.Context, conn *pgx.Conn) (bool, error) {
		id := actor(ctx)
		data := conn.PgConn().CustomData()
		if last, _ := data[actorKey].(string); last == id {
			return true, nil
		}
		if _, err := conn.Exec(ctx, `SELECT set_config('app.user_id', $1, false)`, id); err != nil {
			return false, err // the connection's user is unknown now: drop it
		}
		data[actorKey] = id
		return true, nil
	}
}

// Connect opens a pool, retrying while the database is starting up.
func Connect(ctx context.Context, url string, actor ActorFunc) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.PrepareConn = setActor(actor)
	var lastErr error
	for attempt := 1; attempt <= 15; attempt++ {
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err == nil {
			if err = pool.Ping(ctx); err == nil {
				return pool, nil
			}
			pool.Close()
		}
		lastErr = err
		log.Printf("database not ready (attempt %d): %v", attempt, err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("connect to database: %w", lastErr)
}

// migrationLockID is an arbitrary key for pg_advisory_xact_lock, so two
// instances starting at once do not apply the same migration twice.
const migrationLockID = 727_001

// Migrate applies the embedded SQL files in lexical order. Each file runs once,
// in its own transaction, and is recorded in schema_migrations. Seed data in a
// migration is therefore inserted only once: rows you later edit or delete stay
// that way across restarts.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		if err := applyOnce(ctx, pool, f); err != nil {
			return fmt.Errorf("migration %s: %w", f, err)
		}
	}
	return attachChangeLog(ctx, pool)
}

// attachChangeLog puts the change log trigger on tables that lack it, so a
// table added by a later migration is logged without further work.
func attachChangeLog(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `SELECT attach_change_log_triggers()`)
	if err != nil {
		return fmt.Errorf("attach change log: %w", err)
	}
	skipped, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("attach change log: %w", err)
	}
	if len(skipped) > 0 {
		log.Printf("change log: no permission to log changes of %v (owned by another database user)", skipped)
	}
	return nil
}

func applyOnce(ctx context.Context, pool *pgxpool.Pool, file string) error {
	version := path.Base(file)
	sqlBytes, err := migrations.ReadFile(file)
	if err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, migrationLockID); err != nil {
		return err
	}
	var applied bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&applied); err != nil {
		return err
	}
	if applied {
		return nil
	}
	// No arguments: pgx uses the simple protocol, so a file may hold several statements.
	if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Printf("applied migration %s", version)
	return nil
}
