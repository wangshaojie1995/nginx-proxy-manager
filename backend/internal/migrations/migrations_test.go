package migrations

import (
	"path/filepath"
	"testing"

	"npm/internal/config"
	"npm/internal/database"
)

func open(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("NPM_TEST", "1")
	t.Setenv("NPM_KEYS_FILE", filepath.Join(dir, "keys.json"))
	t.Setenv("NODE_CONFIG_DIR", filepath.Join(dir, "none"))
	t.Setenv("DB_MYSQL_HOST", "")
	t.Setenv("DB_POSTGRES_HOST", "")
	t.Setenv("DB_SQLITE_FILE", filepath.Join(dir, "db.sqlite"))
	if err := config.Load(); err != nil {
		t.Fatal(err)
	}
	if old := database.DB(); old != nil {
		if sqlDB, err := old.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	database.SetDB(nil)
	if _, err := database.Connect(); err != nil {
		t.Fatal(err)
	}
}

func TestUpFreshAndRepeat(t *testing.T) {
	database.SetDB(nil)
	if err := Up(); err == nil {
		t.Fatal("expected disconnected error")
	}
	open(t)
	if err := Up(); err != nil {
		t.Fatal(err)
	}
	if err := Up(); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := database.DB().DB()
	if err != nil {
		t.Fatal(err)
	}
	for _, engine := range []string{"mysql", enginePostgres, "other"} {
		_, _ = knexHistoryExists(sqlDB, engine)
		_ = createHistory(sqlDB, engine)
	}
}

func TestBaselineKnexHistory(t *testing.T) {
	open(t)
	sqlDB, err := database.DB().DB()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`CREATE TABLE migrations (id INTEGER PRIMARY KEY, name TEXT, batch INTEGER, migration_time TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlDB.Exec(`INSERT INTO migrations (name, batch) VALUES ('init', 1)`); err != nil {
		t.Fatal(err)
	}
	if err := Up(); err != nil {
		t.Fatal(err)
	}
	if err := Up(); err != nil {
		t.Fatal(err)
	}
}
