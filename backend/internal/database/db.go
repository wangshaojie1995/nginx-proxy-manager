package database

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"npm/internal/config"

	"github.com/glebarez/sqlite"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

var (
	db *gorm.DB
	mu sync.Mutex
)

// Connect is exported.
func Connect() (*gorm.DB, error) {
	mu.Lock()
	defer mu.Unlock()
	if db != nil {
		return db, nil
	}
	cfg := config.Current.Database
	gcfg := &gorm.Config{
		NamingStrategy: schema.NamingStrategy{SingularTable: true, NoLowerCase: true},
		Logger:         logger.Default.LogMode(logger.Silent),
	}
	var err error
	switch cfg.Engine {
	case "mysql":
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&charset=utf8mb4&loc=UTC",
			cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Name)
		if cfg.SSL {
			tlsName := "npm"
			if err := mysqldriver.RegisterTLSConfig(tlsName, nil); err == nil {
				dsn += "&tls=" + tlsName
			}
		}
		db, err = gorm.Open(mysql.Open(dsn), gcfg)
	case "postgres":
		dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%d sslmode=disable TimeZone=UTC",
			cfg.Host, cfg.User, cfg.Password, cfg.Name, cfg.Port)
		db, err = gorm.Open(postgres.Open(dsn), gcfg)
	default:
		if err := os.MkdirAll(filepath.Dir(cfg.File), 0o750); err != nil && cfg.File != ":memory:" && !filepath.IsAbs(cfg.File) {
			return nil, err
		}
		if cfg.File != ":memory:" {
			_ = os.MkdirAll(filepath.Dir(cfg.File), 0o750)
		}
		db, err = gorm.Open(sqlite.Open(cfg.File), gcfg)
	}
	if err != nil {
		return nil, err
	}
	return db, nil
}

// DB is exported.
func DB() *gorm.DB { return db }

// SetDB is exported.
func SetDB(next *gorm.DB) {
	mu.Lock()
	db = next
	mu.Unlock()
}

// NotDeleted is exported.
func NotDeleted(tx *gorm.DB) *gorm.DB {
	return tx.Where("is_deleted = ?", 0)
}
