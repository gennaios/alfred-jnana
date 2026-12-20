package database

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func assertPragma(t *testing.T, row *sql.Row, expected string, label string) {
	t.Helper()
	var got string
	require.NoError(t, row.Scan(&got), label)
	assert.Equal(t, expected, got, label)
}

func TestInitMemory_CreatesSchemaAndPragmas(t *testing.T) {
	db := &Database{}
	require.NoError(t, db.Init("memory"))
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	require.NotNil(t, db.Db)
	require.NotNil(t, db.Ctx)

	assertPragma(t, db.Db.QueryRowContext(db.Ctx, "PRAGMA foreign_keys;"), "1", "foreign_keys pragma")
	assertPragma(t, db.Db.QueryRowContext(db.Ctx, "PRAGMA synchronous;"), "0", "synchronous pragma for in-memory")

	for _, obj := range []string{"file", "bookmark", "bookmark_view", "file_search", "bookmark_search"} {
		var name string
		err := db.Db.QueryRowContext(
			db.Ctx,
			"SELECT name FROM sqlite_master WHERE (type='table' OR type='view') AND name = ?",
			obj,
		).Scan(&name)
		require.NoError(t, err, "expected schema object %s to exist", obj)
		assert.Equal(t, obj, name)
	}
}

func TestInitForReading_FileDB(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/test.db"

	rwDB := &Database{}
	require.NoError(t, rwDB.Init(dbPath))
	require.NoError(t, rwDB.Close())

	roDB := &Database{}
	require.NoError(t, roDB.InitForReading(dbPath))
	t.Cleanup(func() {
		require.NoError(t, roDB.Close())
	})

	require.NotNil(t, roDB.Db)
	require.NotNil(t, roDB.Ctx)
	require.NoError(t, roDB.Db.PingContext(roDB.Ctx))
}

func TestClose_NilSafe(t *testing.T) {
	var nilDB *Database
	assert.NoError(t, nilDB.Close())

	emptyDB := &Database{}
	assert.NoError(t, emptyDB.Close())
}
