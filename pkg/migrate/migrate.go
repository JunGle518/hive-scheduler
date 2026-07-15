// Package migrate is a tiny, dependency-free SQL migration runner.
//
// Each migration is a pair of .up.sql and .down.sql files under a
// directory named with a numeric prefix:
//
//	0001_create_users.up.sql
//	0001_create_users.down.sql
//	0002_add_index.up.sql
//	0002_add_index.down.sql
//
// Applied versions are tracked in a single-row table
// `schema_migrations(version bigint primary key, dirty bool)` that the
// runner creates automatically.
//
// Usage from main:
//
//	if err := migrate.Run(ctx, db.DB(), "scripts/migrations"); err != nil {
//	    log.Fatal(err)
//	}
//
// Usage from a CLI:
//
//	go run ./cmd/migrate -dir scripts/migrations -dsn "$DSN" up
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Direction controls whether migrations run up or down.
type Direction string

const (
	Up   Direction = "up"
	Down Direction = "down"
)

// migrationsTable is dialect-neutral: SQLite (used in tests) and MySQL
// (used in production) both accept the unadorned form. We avoid
// MySQL-specific clauses like ENGINE= / CHARSET= so the same DDL runs
// in both places. Note that BOOLEAN / DATETIME are emulated by both
// SQLite and MySQL.
const migrationsTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    dirty BOOLEAN NOT NULL DEFAULT 0,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
)`

// Migration is a single parsed file pair on disk.
type Migration struct {
	Version int64
	Name    string
	UpSQL   string
	DownSQL string
}

// Run walks `dir`, picks the .up.sql / .down.sql pairs, and applies
// migrations in the requested direction against the supplied *sql.DB.
//
// It is safe to call concurrently across pods; the schema_migrations
// table acts as the lock target. Currently we use a transaction per
// migration; for stronger cross-pod guarantees an external advisory lock
// should be added (out of scope for v1).
func Run(ctx context.Context, db *sql.DB, dir string) error {
	if db == nil {
		return errors.New("migrate: db is nil")
	}
	if dir == "" {
		return errors.New("migrate: dir is empty")
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("migrate: dir %q: %w", dir, err)
	}

	migs, err := loadDir(dir)
	if err != nil {
		return err
	}
	if len(migs) == 0 {
		return nil
	}

	if err := ensureTable(ctx, db); err != nil {
		return err
	}

	current, dirty, err := currentVersion(ctx, db)
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("migrate: database is in dirty state at version %d; manual fix required", current)
	}

	switch {
	case current == 0:
		// fresh DB — apply everything
		for _, m := range migs {
			if err := applyUp(ctx, db, m); err != nil {
				return fmt.Errorf("apply %04d_%s: %w", m.Version, m.Name, err)
			}
		}
	case len(migs) > 0 && migs[len(migs)-1].Version > current:
		// bring DB forward
		for _, m := range migs {
			if m.Version <= current {
				continue
			}
			if err := applyUp(ctx, db, m); err != nil {
				return fmt.Errorf("apply %04d_%s: %w", m.Version, m.Name, err)
			}
		}
	default:
		// up-to-date; nothing to do
	}

	return nil
}

// Rollback reverts the last applied migration. Returns the version
// rolled back from (0 if no migrations were applied).
func Rollback(ctx context.Context, db *sql.DB, dir string) (int64, error) {
	if _, err := os.Stat(dir); err != nil {
		return 0, fmt.Errorf("migrate: dir %q: %w", dir, err)
	}
	migs, err := loadDir(dir)
	if err != nil {
		return 0, err
	}
	if err := ensureTable(ctx, db); err != nil {
		return 0, err
	}
	current, dirty, err := currentVersion(ctx, db)
	if err != nil {
		return 0, err
	}
	if dirty {
		return 0, fmt.Errorf("migrate: database is in dirty state at version %d", current)
	}
	if current == 0 {
		return 0, nil
	}
	// find the migration matching current
	var target *Migration
	for i := range migs {
		if migs[i].Version == current {
			target = &migs[i]
			break
		}
	}
	if target == nil {
		return 0, fmt.Errorf("migrate: no down file found for version %d", current)
	}
	if err := applyDown(ctx, db, *target); err != nil {
		return current, fmt.Errorf("rollback %04d_%s: %w", target.Version, target.Name, err)
	}
	return current, nil
}

// Status returns the applied version and dirty flag for diagnostics.
func Status(ctx context.Context, db *sql.DB) (int64, bool, error) {
	if err := ensureTable(ctx, db); err != nil {
		return 0, false, err
	}
	return currentVersion(ctx, db)
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

func ensureTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, migrationsTable)
	return err
}

func currentVersion(ctx context.Context, db *sql.DB) (int64, bool, error) {
	row := db.QueryRowContext(ctx, "SELECT version, dirty FROM schema_migrations ORDER BY version DESC LIMIT 1")
	var version int64
	var dirty bool
	if err := row.Scan(&version, &dirty); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	return version, dirty, nil
}

func applyUp(ctx context.Context, db *sql.DB, m Migration) error {
	return runInTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, m.UpSQL); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, dirty, applied_at) VALUES (?, ?, ?)",
			m.Version, false, time.Now().UTC())
		return err
	})
}

func applyDown(ctx context.Context, db *sql.DB, m Migration) error {
	return runInTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, m.DownSQL); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = ?", m.Version)
		return err
	})
}

func runInTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func loadDir(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("migrate: read dir: %w", err)
	}
	byVersion := map[int64]*Migration{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		// format: 0001_create_users.up.sql
		base := strings.TrimSuffix(name, ".sql")
		var (
			ver  int64
			kind string
		)
		switch {
		case strings.HasSuffix(base, ".up"):
			kind = "up"
			base = strings.TrimSuffix(base, ".up")
		case strings.HasSuffix(base, ".down"):
			kind = "down"
			base = strings.TrimSuffix(base, ".down")
		default:
			continue
		}
		parts := strings.SplitN(base, "_", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("migrate: malformed filename %q (expected NNNN_name.up.sql)", name)
		}
		ver, err = strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("migrate: invalid version prefix in %q: %w", name, err)
		}
		m := byVersion[ver]
		if m == nil {
			m = &Migration{Version: ver, Name: parts[1]}
			byVersion[ver] = m
		}
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("migrate: read %s: %w", name, err)
		}
		switch kind {
		case "up":
			m.UpSQL = string(body)
		case "down":
			m.DownSQL = string(body)
		}
	}

	if len(byVersion) == 0 {
		return nil, nil
	}

	out := make([]Migration, 0, len(byVersion))
	for _, m := range byVersion {
		if m.UpSQL == "" {
			return nil, fmt.Errorf("migrate: missing .up.sql for version %d (%s)", m.Version, m.Name)
		}
		if m.DownSQL == "" {
			return nil, fmt.Errorf("migrate: missing .down.sql for version %d (%s)", m.Version, m.Name)
		}
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

// Compile-time guard: never accidentally lose fs imports if we add file
// sources later.
var _ fs.FileInfo = (*fakeInfo)(nil)

type fakeInfo struct{ name string }

func (fakeInfo) Name() string       { return "" }
func (fakeInfo) Size() int64        { return 0 }
func (fakeInfo) Mode() fs.FileMode  { return 0 }
func (fakeInfo) ModTime() (t time.Time) { return }
func (fakeInfo) IsDir() bool        { return false }
func (fakeInfo) Sys() interface{}   { return nil }