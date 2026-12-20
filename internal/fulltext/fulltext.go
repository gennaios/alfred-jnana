package fulltext

import (
	"context"
	"database/sql"
)

type QueryExecer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func BookmarksCreate(ctx context.Context, q QueryExecer, fileID int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO bookmark_search(rowid, title, section, name, file_title, creator, subject, publisher)
		SELECT id, title, section, name, file_title, creator, subject, publisher
		FROM bookmark_view
		WHERE file_id = ?
		ORDER BY id`, fileID)
	return err
}

func BookmarksDelete(ctx context.Context, q QueryExecer, fileID int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO bookmark_search(bookmark_search, rowid, title, section, name, file_title, creator, subject, publisher)
		SELECT 'delete', id, title, section, name, file_title, creator, subject, publisher
		FROM bookmark_view
		WHERE file_id = ?
		ORDER BY id`, fileID)
	return err
}

func FileCreate(ctx context.Context, q QueryExecer, fileID int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO file_search(rowid, name, title, creator, subject, publisher, description)
		SELECT id, name, title, creator, subject, publisher, description
		FROM file
		WHERE id = ?`, fileID)
	return err
}

func FileDelete(ctx context.Context, q QueryExecer, fileID int64) error {
	_, err := q.ExecContext(ctx, `
		INSERT INTO file_search(file_search, rowid, name, title, creator, subject, publisher, description)
		SELECT 'delete', id, name, title, creator, subject, publisher, description
		FROM file
		WHERE id = ?`, fileID)
	return err
}
