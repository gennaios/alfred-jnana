package fulltext

import (
	"testing"

	"jnana/internal/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newFulltextTestDB(t *testing.T) *database.Database {
	t.Helper()
	db := &database.Database{}
	require.NoError(t, db.Init("memory"))
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return db
}

func TestFileCreateAndDelete(t *testing.T) {
	db := newFulltextTestDB(t)

	res, err := db.Db.ExecContext(db.Ctx, `
		INSERT INTO file (path, name, format, size, title, creator, subject, publisher, description, date_created, date_modified, hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)`,
		"/tmp/book.epub", "book.epub", 1, int64(1234), "Distributed Systems", "Alice Author", "Systems", "Acme Press", "Consensus notes", "hash123",
	)
	require.NoError(t, err)
	fileID, err := res.LastInsertId()
	require.NoError(t, err)

	require.NoError(t, FileCreate(db.Ctx, db.Db, fileID))

	var count int
	err = db.Db.QueryRowContext(db.Ctx, `
		SELECT COUNT(*) FROM file_search WHERE file_search MATCH ?`,
		"distributed*",
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	require.NoError(t, FileDelete(db.Ctx, db.Db, fileID))

	err = db.Db.QueryRowContext(db.Ctx, `
		SELECT COUNT(*) FROM file_search WHERE file_search MATCH ?`,
		"distributed*",
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}

func TestBookmarksCreateAndDelete(t *testing.T) {
	db := newFulltextTestDB(t)

	res, err := db.Db.ExecContext(db.Ctx, `
		INSERT INTO file (path, name, format, size, title, creator, subject, publisher, date_created, date_modified, hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, ?)`,
		"/tmp/guide.pdf", "guide.pdf", 2, int64(4567), "Raft Guide", "Bob Writer", "Consensus", "O'Reilly", "hash456",
	)
	require.NoError(t, err)
	fileID, err := res.LastInsertId()
	require.NoError(t, err)

	_, err = db.Db.ExecContext(db.Ctx, `
		INSERT INTO bookmark (file_id, title, section, destination)
		VALUES (?, ?, ?, ?)`,
		fileID, "Leader Election", "Chapter 2", "14",
	)
	require.NoError(t, err)

	require.NoError(t, BookmarksCreate(db.Ctx, db.Db, fileID))

	var count int
	err = db.Db.QueryRowContext(db.Ctx, `
		SELECT COUNT(*) FROM bookmark_search WHERE bookmark_search MATCH ?`,
		"election*",
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	require.NoError(t, BookmarksDelete(db.Ctx, db.Db, fileID))

	err = db.Db.QueryRowContext(db.Ctx, `
		SELECT COUNT(*) FROM bookmark_search WHERE bookmark_search MATCH ?`,
		"election*",
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count)
}
