package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dsn := strings.TrimSpace(os.Getenv("DB_DSN"))
	if dsn == "" {
		log.Fatal("DB_DSN is required")
	}

	dir := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR"))
	if dir == "" {
		dir = "./internal/db/migrations"
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	// Ensure migration tracking table exists
	if err := ensureMigrationsTable(db); err != nil {
		log.Fatal(err)
	}

	upFiles, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	if err != nil {
		log.Fatal(err)
	}
	sort.Strings(upFiles)

	if len(upFiles) == 0 {
		log.Fatalf("no migrations found: %s/*.up.sql", dir)
	}

	applied := 0
	skipped := 0

	for _, f := range upFiles {
		version := filepath.Base(f)

		done, err := isApplied(db, version)
		if err != nil {
			log.Fatal(err)
		}
		if done {
			fmt.Println("Skipping (already applied):", version)
			skipped++
			continue
		}

		b, err := os.ReadFile(f)
		if err != nil {
			log.Fatal(err)
		}
		sqlText := strings.TrimSpace(string(b))
		if sqlText == "" {
			fmt.Println("Skipping (empty):", version)
			continue
		}

		fmt.Println("Applying:", version)

		tx, err := db.Begin()
		if err != nil {
			log.Fatal(err)
		}

		if _, err := tx.Exec(sqlText); err != nil {
			_ = tx.Rollback()
			log.Fatalf("migration failed (%s): %v", version, err)
		}

		if err := markApplied(tx, version); err != nil {
			_ = tx.Rollback()
			log.Fatalf("failed to mark applied (%s): %v", version, err)
		}

		if err := tx.Commit(); err != nil {
			log.Fatal(err)
		}

		applied++
	}

	fmt.Printf("Migrations applied: %d, skipped: %d\n", applied, skipped)
}

func ensureMigrationsTable(db *sql.DB) error {
	const q = `
CREATE TABLE IF NOT EXISTS schema_migrations (
  version    text PRIMARY KEY,
  applied_at timestamptz NOT NULL DEFAULT now()
);`
	_, err := db.Exec(q)
	return err
}

func isApplied(db *sql.DB, version string) (bool, error) {
	const q = `SELECT 1 FROM schema_migrations WHERE version = $1 LIMIT 1;`
	var one int
	err := db.QueryRow(q, version).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func markApplied(tx *sql.Tx, version string) error {
	const q = `INSERT INTO schema_migrations (version, applied_at) VALUES ($1, $2);`
	_, err := tx.Exec(q, version, time.Now().UTC())
	return err
}
