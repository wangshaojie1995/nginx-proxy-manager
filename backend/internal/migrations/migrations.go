package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"time"

	npembed "npm/embed"
	"npm/internal/config"
	"npm/internal/database"

	polyschema "github.com/jc21/polyschema/v1"
)

const historyTable = "schema_migrations"

// Up is exported.
func Up() error {
	db := database.DB()
	if db == nil {
		return errors.New("database is not connected")
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	engine := config.Current.Database.Engine
	if engine == "" {
		engine = "sqlite"
	}
	if err := baselineExisting(sqlDB, engine); err != nil {
		return err
	}
	dialect := polyschema.DialectByName(engine)
	if dialect == nil {
		return fmt.Errorf("unsupported database driver %q", engine)
	}
	files, err := fs.Sub(npembed.MigrationFiles, "migrations")
	if err != nil {
		return err
	}
	m := polyschema.New(sqlDB, dialect, polyschema.WithTable(historyTable), polyschema.WithLogger(slog.Default()))
	return m.Up(context.Background(), files)
}

func baselineExisting(sqlDB *sql.DB, engine string) error {
	exists, err := knexHistoryExists(sqlDB, engine)
	if err != nil || !exists {
		return err
	}
	files, err := fs.Sub(npembed.MigrationFiles, "migrations")
	if err != nil {
		return err
	}
	parsed, err := polyschema.Load(files)
	if err != nil {
		return err
	}
	if err := createHistory(sqlDB, engine); err != nil {
		return err
	}
	for _, f := range parsed {
		var n int
		if err := sqlDB.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE version = ?", historyTable), f.Version).Scan(&n); err != nil {
			q := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE version = $1", historyTable)
			if engine != enginePostgres {
				return err
			}
			if err := sqlDB.QueryRow(q, f.Version).Scan(&n); err != nil {
				return err
			}
		}
		if n > 0 {
			continue
		}
		applied := time.Now().UTC().Format("2006-01-02 15:04:05")
		if engine == enginePostgres {
			_, err = sqlDB.Exec(fmt.Sprintf("INSERT INTO %s (version, name, checksum, applied_at) VALUES ($1, $2, $3, $4)", historyTable), f.Version, f.Name, f.Checksum, applied)
		} else {
			_, err = sqlDB.Exec(fmt.Sprintf("INSERT INTO %s (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)", historyTable), f.Version, f.Name, f.Checksum, applied)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func knexHistoryExists(sqlDB *sql.DB, engine string) (bool, error) {
	switch engine {
	case "mysql":
		var n int
		err := sqlDB.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = 'migrations'`).Scan(&n)
		return n > 0, err
	case enginePostgres:
		var n int
		err := sqlDB.QueryRow(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = 'migrations'`).Scan(&n)
		return n > 0, err
	default:
		var name string
		err := sqlDB.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'migrations'`).Scan(&name)
		if err == sql.ErrNoRows {
			return false, nil
		}
		return err == nil, err
	}
}

func createHistory(sqlDB *sql.DB, engine string) error {
	var q string
	switch engine {
	case "mysql":
		q = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT NOT NULL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			checksum VARCHAR(64) NOT NULL,
			applied_at DATETIME NOT NULL
		)`
	case enginePostgres:
		q = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT NOT NULL PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			checksum VARCHAR(64) NOT NULL,
			applied_at TIMESTAMP NOT NULL
		)`
	default:
		q = `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER NOT NULL PRIMARY KEY,
			name TEXT NOT NULL,
			checksum TEXT NOT NULL,
			applied_at TEXT NOT NULL
		)`
	}
	_, err := sqlDB.Exec(q)
	return err
}
