// Command migrate is the standalone migration runner for the Hive
// Scheduler control plane.
//
// Usage:
//
//	migrate -dir scripts/migrations -dsn "$DATABASE_DSN" up
//	migrate -dir scripts/migrations -dsn "$DATABASE_DSN" down
//	migrate -dir scripts/migrations -dsn "$DATABASE_DSN" status
//
// It deliberately has no dependency on the rest of the project so it can
// be invoked from CI / init containers without compiling the rest of the
// scheduler binary tree.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/hive-scheduler/hive-scheduler/pkg/migrate"
)

func main() {
	dir := flag.String("dir", "scripts/migrations", "directory containing .up.sql / .down.sql pairs")
	dsn := flag.String("dsn", os.Getenv("DATABASE_DSN"), "MySQL DSN (overrides DATABASE_DSN)")
	cmd := flag.String("cmd", "up", "command: up | down | status")
	flag.Parse()

	if *dsn == "" {
		fmt.Fprintln(os.Stderr, "ERROR: -dsn or DATABASE_DSN is required")
		os.Exit(2)
	}

	db, err := sql.Open("mysql", *dsn)
	if err != nil {
		fatal("open: %v", err)
	}
	defer db.Close()

	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch *cmd {
	case "up":
		if err := migrate.Run(ctx, db, *dir); err != nil {
			fatal("up: %v", err)
		}
		fmt.Println("migrations applied")

	case "down":
		v, err := migrate.Rollback(ctx, db, *dir)
		if err != nil {
			fatal("down: %v", err)
		}
		if v == 0 {
			fmt.Println("nothing to roll back")
		} else {
			fmt.Printf("rolled back version %d\n", v)
		}

	case "status":
		v, dirty, err := migrate.Status(ctx, db)
		if err != nil {
			fatal("status: %v", err)
		}
		fmt.Printf("version=%d dirty=%v\n", v, dirty)

	default:
		fmt.Fprintf(os.Stderr, "ERROR: unknown command %q (use up|down|status)\n", *cmd)
		os.Exit(2)
	}
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "migrate: "+format+"\n", args...)
	os.Exit(1)
}