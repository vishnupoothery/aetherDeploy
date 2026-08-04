// Package repository provides the sqlite-backed persistence for AetherDeploy.
package repository

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Repositories bundles every persistence seam used by the application layer.
type Repositories struct {
	Users       domain.UserRepository
	Projects    domain.ProjectRepository
	Deployments domain.DeploymentRepository
	Logs        domain.LogRepository
	Events      domain.WebhookEventRepository
	Settings    domain.SettingRepository

	db *sql.DB
}

// Open connects (and migrates) to the sqlite database at path, returning a
// Repositories bundle.
func Open(ctx context.Context, path string) (*Repositories, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	if _, err := db.ExecContext(ctx, `
		PRAGMA journal_mode=WAL;
		PRAGMA foreign_keys=ON;
		PRAGMA busy_timeout=5000;
	`); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite pragmas: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return &Repositories{
		Users:       &userRepo{db: db},
		Projects:    &projectRepo{db: db},
		Deployments: &deploymentRepo{db: db},
		Logs:        &logRepo{db: db},
		Events:      &webhookEventRepo{db: db},
		Settings:    &settingRepo{db: db},
		db:          db,
	}, nil
}

// migrate applies pending embedded migrations using PRAGMA user_version.
func migrate(ctx context.Context, db *sql.DB) error {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("read migrations dir: %w", err)
	}
	// Schema version count = number of migration files.
	schemaVersion := len(entries)
	if schemaVersion == 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS _schema_version (version INTEGER NOT NULL)`); err != nil {
		return fmt.Errorf("ensure schema version table: %w", err)
	}
	var current int
	row := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM _schema_version`)
	if err := row.Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	for v := current + 1; v <= schemaVersion; v++ {
		name := entries[v-1].Name()
		b, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(b)); err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO _schema_version (version) VALUES (?)`, v); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Ping verifies the database is reachable.
func (r *Repositories) Ping(ctx context.Context) error {
	return r.db.PingContext(ctx)
}

// Close closes the underlying database.
func (r *Repositories) Close() error {
	return r.db.Close()
}