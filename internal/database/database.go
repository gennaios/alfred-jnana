package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Database struct {
	Db  *sql.DB
	Ctx context.Context
}

// Init opens SQLite for read/write and creates tables if needed.
func (db *Database) Init(dbFilePath string) error {
	var dsn string
	if dbFilePath == "memory" {
		dsn = "file::memory:?mode=memory&cache=shared&_foreign_keys=1&_synchronous=OFF"
	} else {
		dsn = fmt.Sprintf("file:%s?_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=1&_busy_timeout=5000", dbFilePath)
	}

	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return err
	}

	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(time.Minute)

	db.Db = conn
	db.Ctx = context.Background()

	if err := db.Db.PingContext(db.Ctx); err != nil {
		_ = db.Db.Close()
		return err
	}

	if dbFilePath != "memory" {
		_, _ = db.Db.ExecContext(db.Ctx, `PRAGMA auto_vacuum = INCREMENTAL; PRAGMA temp_store = MEMORY;`)
	}

	var name string
	err = db.Db.QueryRowContext(db.Ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='file'`).Scan(&name)
	if err == sql.ErrNoRows || name != "file" {
		return db.createTables()
	}
	return err
}

// InitForReading opens SQLite read-only for fastest Alfred script filter searches.
func (db *Database) InitForReading(dbFilePath string) error {
	dsn := fmt.Sprintf("file:%s?mode=ro&_journal_mode=WAL&_busy_timeout=5000", dbFilePath)
	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return err
	}

	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(time.Minute)

	db.Db = conn
	db.Ctx = context.Background()
	return db.Db.PingContext(db.Ctx)
}

func (db *Database) Close() error {
	if db == nil || db.Db == nil {
		return nil
	}
	return db.Db.Close()
}

func (db *Database) createTables() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS file (
			id INTEGER NOT NULL PRIMARY KEY,
			path TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			format INTEGER NOT NULL,
			size INTEGER NOT NULL,
			title TEXT,
			creator TEXT,
			subject TEXT,
			publisher TEXT,
			publisher_id INTEGER,
			language TEXT,
			description TEXT,
			isbn TEXT,
			series TEXT,
			date_created DATETIME NOT NULL,
			date_modified DATETIME NOT NULL,
			date_accessed DATETIME,
			rating INTEGER,
			hash VARCHAR(64) NOT NULL,
			inode TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_file_hash ON file(hash)`,
		`CREATE INDEX IF NOT EXISTS idx_file_inode ON file(inode)`,
		`CREATE INDEX IF NOT EXISTS idx_file_date_accessed ON file(date_accessed DESC)`,
		`CREATE TABLE IF NOT EXISTS bookmark (
			id INTEGER NOT NULL PRIMARY KEY,
			file_id INTEGER NOT NULL,
			title TEXT,
			section TEXT,
			destination TEXT NOT NULL,
			FOREIGN KEY (file_id) REFERENCES file (id) ON DELETE CASCADE ON UPDATE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_bookmark_file_id ON bookmark(file_id)`,
		`CREATE VIEW IF NOT EXISTS bookmark_view AS SELECT
			bookmark.id,
			file.id AS file_id,
			bookmark.title,
			bookmark.section,
			file.name,
			file.title AS file_title,
			file.creator,
			file.subject,
			file.publisher
		FROM bookmark
		INNER JOIN file ON file.id = bookmark.file_id`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS file_search USING fts5(
			name,
			title,
			creator,
			subject,
			publisher,
			description,
			content='file',
			content_rowid='id',
			prefix='3',
			tokenize='porter unicode61 remove_diacritics 2'
		)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS bookmark_search USING fts5(
			title,
			section,
			name,
			file_title,
			creator,
			subject,
			publisher,
			content='bookmark_view',
			content_rowid='id',
			prefix='3',
			tokenize='porter unicode61 remove_diacritics 2'
		)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Db.ExecContext(db.Ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
