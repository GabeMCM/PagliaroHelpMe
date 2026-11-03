package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type dialect string

const (
	dialectSQLite        dialect = "sqlite"
	dialectPostgres      dialect = "postgres"
	inMemoryDatabasePath         = ":memory:"
)

type Store struct {
	db        *sql.DB
	dbPath    string
	dialect   dialect
	exportDir string
}

func OpenStore(dbPath string) (*Store, error) {
	if dbPath == "" {
		dbPath = "data/app.db"
	}
	if dbPath != inMemoryDatabasePath {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, err
		}
	}

	dsn := "file::memory:?cache=shared"
	if dbPath != inMemoryDatabasePath {
		dsn = fmt.Sprintf("file:%s?_foreign_keys=1", dbPath)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	store := &Store{db: db, dbPath: dbPath, dialect: dialectSQLite, exportDir: defaultExportDir(dbPath)}
	if err := store.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func OpenPostgresStore(databaseURL string) (*Store, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("DATABASE_URL is required")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(30 * time.Minute)

	store := &Store{db: db, dialect: dialectPostgres, exportDir: defaultExportDir("")}
	if err := store.Migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (store *Store) Close() error {
	if store == nil || store.db == nil {
		return nil
	}
	return store.db.Close()
}

func (store *Store) bind(position int) string {
	if store.dialect == dialectPostgres {
		return "$" + strconv.Itoa(position)
	}
	return "?"
}

func (store *Store) sqliteColumns(ctx context.Context, table string) (map[string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name string
		var fieldType string
		var notNull int
		var defaultValue sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &fieldType, &notNull, &defaultValue, &pk); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

func defaultExportDir(dbPath string) string {
	if value := os.Getenv("EXPORT_DIR"); value != "" {
		return value
	}
	if os.Getenv("DATABASE_URL") != "" {
		return filepath.Join(os.TempDir(), "pagliaro-exports")
	}
	if dbPath != "" && dbPath != inMemoryDatabasePath {
		return filepath.Join(filepath.Dir(dbPath), "exports")
	}
	return filepath.Join("data", "exports")
}
