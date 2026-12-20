package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	aw "github.com/deanishe/awgo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestStore(t *testing.T, ttl time.Duration) (*Store, string, string) {
	t.Helper()
	tmpDir := t.TempDir()
	wfDir := filepath.Join(tmpDir, "wf")
	coversDir := filepath.Join(tmpDir, "covers")
	dbPath := filepath.Join(tmpDir, "jnana.db")

	require.NoError(t, os.MkdirAll(wfDir, 0o755))
	require.NoError(t, os.MkdirAll(coversDir, 0o755))
	require.NoError(t, os.WriteFile(dbPath, []byte("db-v1"), 0o644))

	t.Setenv("alfred_workflow_cache", filepath.Join(wfDir, "cache"))
	t.Setenv("alfred_workflow_data", filepath.Join(wfDir, "data"))

	wf := aw.New()
	store := New(wf, dbPath, coversDir, ttl)
	return store, dbPath, coversDir
}

func TestQueryCache_SaveLoadAndDBChangeInvalidation(t *testing.T) {
	store, dbPath, _ := newTestStore(t, 30*time.Second)

	type sampleItem struct {
		ID    int    `json:"id"`
		Title string `json:"title"`
	}

	input := []sampleItem{{ID: 1, Title: "First Note"}}
	SaveQuery(store, "all", "note", input)

	var loaded []sampleItem
	require.True(t, LoadQuery(store, "all", "note", &loaded))
	assert.Equal(t, input, loaded)

	// Changing the underlying DB file changes the fingerprint so a new key is used.
	time.Sleep(10 * time.Millisecond)
	require.NoError(t, os.WriteFile(dbPath, []byte("db-v2-modified"), 0o644))

	var afterChange []sampleItem
	assert.False(t, LoadQuery(store, "all", "note", &afterChange))
}

func TestCoverIcon_CachedImageAndFallback(t *testing.T) {
	store, _, coversDir := newTestStore(t, 30*time.Second)

	// Fallback when no cover PNG exists.
	fallback := store.CoverIcon("99", "/books/sample.epub")
	require.NotNil(t, fallback)
	assert.Equal(t, "/books/sample.epub", fallback.Value)
	assert.Equal(t, aw.IconTypeFileIcon, fallback.Type)

	// Cached image when <fileID>.png exists.
	coverPNG := filepath.Join(coversDir, "42.png")
	require.NoError(t, os.WriteFile(coverPNG, []byte("fake-png"), 0o644))

	icon := store.CoverIcon("42", "/books/sample.epub")
	require.NotNil(t, icon)
	assert.Equal(t, coverPNG, icon.Value)
	assert.Equal(t, aw.IconTypeImage, icon.Type)
}
