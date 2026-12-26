package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrationsFS embed.FS

// Dialect identifies the active SQL backend.
type Dialect string

const (
	DialectSQLite   Dialect = "sqlite"
	DialectPostgres Dialect = "postgres"
)

// DB wraps *sql.DB with dialect-aware placeholder rebinding so the same
// explicit SQL queries execute cleanly on both SQLite and PostgreSQL.
type DB struct {
	SQL     *sql.DB
	Dialect Dialect
}

// Open connects to SQLite (default, pure Go, WAL + foreign keys) or PostgreSQL.
func Open(ctx context.Context, driver, dsn string) (*DB, error) {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "sqlite", "sqlite3":
		if dsn == "" {
			dsn = "./data/greenroom.db"
		}
		if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
			if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
				return nil, fmt.Errorf("create sqlite dir: %w", err)
			}
		}
		sqlDB, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, fmt.Errorf("open sqlite: %w", err)
		}
		// Keep single writer pool for SQLite to prevent SQLITE_BUSY under concurrent writes.
		sqlDB.SetMaxOpenConns(1)
		if err := sqlDB.PingContext(ctx); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("ping sqlite: %w", err)
		}
		pragmas := []string{
			"PRAGMA journal_mode = WAL;",
			"PRAGMA foreign_keys = ON;",
			"PRAGMA busy_timeout = 5000;",
		}
		for _, p := range pragmas {
			if _, err := sqlDB.ExecContext(ctx, p); err != nil {
				_ = sqlDB.Close()
				return nil, fmt.Errorf("apply sqlite pragma %q: %w", p, err)
			}
		}
		return &DB{SQL: sqlDB, Dialect: DialectSQLite}, nil

	case "postgres", "postgresql", "pgx":
		if dsn == "" {
			return nil, fmt.Errorf("postgres driver requires GREENROOM_DB_DSN")
		}
		sqlDB, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, fmt.Errorf("open postgres: %w", err)
		}
		sqlDB.SetMaxOpenConns(20)
		sqlDB.SetMaxIdleConns(5)
		sqlDB.SetConnMaxLifetime(30 * time.Minute)
		if err := sqlDB.PingContext(ctx); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("ping postgres: %w", err)
		}
		return &DB{SQL: sqlDB, Dialect: DialectPostgres}, nil

	default:
		return nil, fmt.Errorf("unsupported database driver %q (expected sqlite or postgres)", driver)
	}
}

// Close closes the underlying connection pool.
func (d *DB) Close() error {
	if d == nil || d.SQL == nil {
		return nil
	}
	return d.SQL.Close()
}

// Rebind translates `?` placeholders to `$1, $2, ...` when running against PostgreSQL.
func (d *DB) Rebind(query string) string {
	if d.Dialect != DialectPostgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(idx))
			idx++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

func (d *DB) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.SQL.ExecContext(ctx, d.Rebind(query), args...)
}

func (d *DB) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.SQL.QueryContext(ctx, d.Rebind(query), args...)
}

func (d *DB) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return d.SQL.QueryRowContext(ctx, d.Rebind(query), args...)
}

// Migrate applies embedded SQL migrations for the active dialect.
func (d *DB) Migrate(ctx context.Context) error {
	dir := "migrations/sqlite"
	if d.Dialect == DialectPostgres {
		dir = "migrations/postgres"
	}
	content, err := migrationsFS.ReadFile(dir + "/001_init.sql")
	if err != nil {
		return fmt.Errorf("read migration 001: %w", err)
	}
	if _, err := d.SQL.ExecContext(ctx, string(content)); err != nil {
		return fmt.Errorf("apply migration 001 (%s): %w", d.Dialect, err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if d.Dialect == DialectPostgres {
		_, err = d.SQL.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, applied_at) VALUES ($1, $2) ON CONFLICT (version) DO NOTHING",
			1, now,
		)
	} else {
		_, err = d.SQL.ExecContext(ctx,
			"INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (?, ?)",
			1, now,
		)
	}
	return err
}
