package migrate

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	// SQLite in-memory is fine for unit tests; we only exercise the
	// schema_migrations bookkeeping and a fake user table.
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func writeMigration(t *testing.T, dir, name, up, down string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".up.sql"), []byte(up), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".down.sql"), []byte(down), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRun_AppliesMigrationsOnFreshDB(t *testing.T) {
	dir := t.TempDir()
	writeMigration(t, dir, "0001_create_users",
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL);`,
		`DROP TABLE users;`)
	writeMigration(t, dir, "0002_add_email",
		`ALTER TABLE users ADD COLUMN email TEXT;`,
		`ALTER TABLE users DROP COLUMN email;`)

	db := newTestDB(t)
	ctx := context.Background()
	if err := Run(ctx, db, dir); err != nil {
		t.Fatalf("Run: %v", err)
	}

	ver, dirty, err := Status(ctx, db)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if ver != 2 {
		t.Errorf("version: got %d, want 2", ver)
	}
	if dirty {
		t.Errorf("dirty should be false")
	}

	// ensure both tables / columns actually exist
	rows, err := db.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name='users'")
	if err != nil {
		t.Fatal(err)
	}
	if !rows.Next() {
		t.Error("users table missing")
	}
	rows.Close()

	rows, err = db.QueryContext(ctx, "SELECT email FROM users LIMIT 1")
	if err != nil {
		t.Errorf("email column missing: %v", err)
	}
	rows.Close()
}

func TestRun_Idempotent(t *testing.T) {
	dir := t.TempDir()
	writeMigration(t, dir, "0001_init",
		`CREATE TABLE x (id INTEGER PRIMARY KEY);`,
		`DROP TABLE x;`)

	db := newTestDB(t)
	ctx := context.Background()
	if err := Run(ctx, db, dir); err != nil {
		t.Fatal(err)
	}
	// running again should be a no-op
	if err := Run(ctx, db, dir); err != nil {
		t.Errorf("second Run should be idempotent, got %v", err)
	}
	ver, _, _ := Status(ctx, db)
	if ver != 1 {
		t.Errorf("version: got %d, want 1", ver)
	}
}

func TestRollback_RemovesLastMigration(t *testing.T) {
	dir := t.TempDir()
	writeMigration(t, dir, "0001_create_x",
		`CREATE TABLE x (id INTEGER PRIMARY KEY);`,
		`DROP TABLE x;`)
	writeMigration(t, dir, "0002_create_y",
		`CREATE TABLE y (id INTEGER PRIMARY KEY);`,
		`DROP TABLE y;`)

	db := newTestDB(t)
	ctx := context.Background()
	if err := Run(ctx, db, dir); err != nil {
		t.Fatal(err)
	}

	rolledFrom, err := Rollback(ctx, db, dir)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rolledFrom != 2 {
		t.Errorf("rolled back from: got %d, want 2", rolledFrom)
	}
	ver, _, _ := Status(ctx, db)
	if ver != 1 {
		t.Errorf("version after rollback: got %d, want 1", ver)
	}
}

func TestRun_DetectsDirtyState(t *testing.T) {
	dir := t.TempDir()
	writeMigration(t, dir, "0001_create_z",
		`CREATE TABLE z (id INTEGER PRIMARY KEY);`,
		`DROP TABLE z;`)

	db := newTestDB(t)
	ctx := context.Background()
	if err := Run(ctx, db, dir); err != nil {
		t.Fatal(err)
	}
	// manually mark dirty to simulate a failed previous run
	if _, err := db.ExecContext(ctx, "UPDATE schema_migrations SET dirty = 1"); err != nil {
		t.Fatal(err)
	}
	err := Run(ctx, db, dir)
	if err == nil || !contains(err.Error(), "dirty") {
		t.Errorf("expected dirty-state error, got %v", err)
	}
}

func TestRun_MissingDir(t *testing.T) {
	db := newTestDB(t)
	err := Run(context.Background(), db, "/nope/does/not/exist")
	if err == nil {
		t.Error("expected error for missing dir")
	}
}

func TestRun_MalformedFilename(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bogus.sql"), []byte("X"), 0o644); err != nil {
		t.Fatal(err)
	}
	db := newTestDB(t)
	err := Run(context.Background(), db, dir)
	// bogus.sql is not a recognised NNNN_name.{up,down}.sql so it is
	// skipped; loadDir returns an empty list → Run is a no-op → nil err.
	if err != nil {
		t.Errorf("unexpected error for unrecognised file: %v", err)
	}
}

func TestRun_MissingDownFile(t *testing.T) {
	dir := t.TempDir()
	// up only, no down
	if err := os.WriteFile(filepath.Join(dir, "0001_init.up.sql"),
		[]byte("CREATE TABLE a (id INTEGER PRIMARY KEY);"), 0o644); err != nil {
		t.Fatal(err)
	}
	db := newTestDB(t)
	err := Run(context.Background(), db, dir)
	if err == nil || !contains(err.Error(), ".down.sql") {
		t.Errorf("expected missing-down-file error, got %v", err)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}