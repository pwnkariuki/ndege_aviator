package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"ndege/internal/config"

	_ "github.com/lib/pq"
)

func Connect(cfg config.Config) (*sql.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName,
	)
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	if err = db.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func Migrate(db *sql.DB) error {
	migrationsDir := os.Getenv("MIGRATIONS_DIR")
	if migrationsDir == "" {
		// Try several candidate locations so the server works whether run
		// via `go run`, a built binary, or inside a container.
		candidates := []string{
			filepath.Join(filepath.Dir(filepath.Dir(os.Args[0])), "migrations"),
			"migrations",
			filepath.Join(".", "migrations"),
			filepath.Join("..", "migrations"),
		}
		for _, c := range candidates {
			if info, err := os.Stat(filepath.Join(c, "001_init.sql")); err == nil && !info.IsDir() {
				migrationsDir = c
				break
			}
		}
		if migrationsDir == "" {
			migrationsDir = "migrations"
		}
	}
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".sql" {
			continue
		}
		schema, err := os.ReadFile(filepath.Join(migrationsDir, entry.Name()))
		if err != nil {
			return err
		}
		if _, err := db.Exec(string(schema)); err != nil {
			return fmt.Errorf("migration %s: %w", entry.Name(), err)
		}
	}
	return nil
}
