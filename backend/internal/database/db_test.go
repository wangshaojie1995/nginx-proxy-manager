package database

import (
	"os"
	"path/filepath"
	"testing"

	"npm/internal/config"
)

func TestConnectSQLite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NPM_TEST", "1")
	t.Setenv("NPM_KEYS_FILE", filepath.Join(dir, "keys.json"))
	t.Setenv("NODE_CONFIG_DIR", filepath.Join(dir, "none"))
	t.Setenv("DB_MYSQL_HOST", "")
	t.Setenv("DB_POSTGRES_HOST", "")
	t.Setenv("DB_SQLITE_FILE", filepath.Join(dir, "nested", "db.sqlite"))
	if err := config.Load(); err != nil {
		t.Fatal(err)
	}
	SetDB(nil)
	db, err := Connect()
	if err != nil || db == nil || DB() == nil {
		t.Fatal(err)
	}
	again, err := Connect()
	if err != nil || again != db {
		t.Fatal(err)
	}
	q := NotDeleted(db)
	if q == nil {
		t.Fatal("nil query")
	}
	SetDB(nil)
	if DB() != nil {
		t.Fatal("expected nil")
	}
	file := filepath.Join(dir, "notdir")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	config.Current.Database.Engine = "sqlite"
	config.Current.Database.File = filepath.Join(file, "child.sqlite")
	if _, err := Connect(); err == nil {
		t.Fatal("expected sqlite open error")
	}
	SetDB(nil)
	config.Current.Database = config.Database{Engine: "mysql", Host: "127.0.0.1", Port: 1, User: "u", Password: "p", Name: "n", SSL: true}
	if _, err := Connect(); err == nil {
		t.Fatal("expected mysql dial error")
	}
	SetDB(nil)
	config.Current.Database = config.Database{Engine: "postgres", Host: "127.0.0.1", Port: 1, User: "u", Password: "p", Name: "n"}
	if _, err := Connect(); err == nil {
		t.Fatal("expected postgres dial error")
	}
	SetDB(nil)
}
