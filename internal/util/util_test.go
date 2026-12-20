package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestICloudPlaceholderPath(t *testing.T) {
	cloudPath := "/Users/test/Library/Mobile Documents/iCloud~com~apple~iBooks/Documents/Book.epub"
	got := ICloudPlaceholderPath(cloudPath)
	want := "/Users/test/Library/Mobile Documents/iCloud~com~apple~iBooks/Documents/.Book.epub.icloud"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	localPath := "/Users/test/Books/Book.epub"
	if gotLocal := ICloudPlaceholderPath(localPath); gotLocal != "" {
		t.Fatalf("expected empty string for non-iCloud path, got %q", gotLocal)
	}
}

func TestFileAvailableOrCloud(t *testing.T) {
	tmpDir := t.TempDir()
	cloudDir := filepath.Join(tmpDir, "Library/Mobile Documents/com~apple~CloudDocs/Books")
	if err := os.MkdirAll(cloudDir, 0o755); err != nil {
		t.Fatal(err)
	}

	bookPath := filepath.Join(cloudDir, "sample.epub")
	placeholderPath := filepath.Join(cloudDir, ".sample.epub.icloud")

	if err := os.WriteFile(placeholderPath, []byte("placeholder"), 0o644); err != nil {
		t.Fatal(err)
	}
	local, offloaded := FileAvailableOrCloud(bookPath)
	if local || !offloaded {
		t.Fatalf("expected offloaded=true, local=false; got local=%v offloaded=%v", local, offloaded)
	}

	if err := os.WriteFile(bookPath, []byte("epub-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	local, offloaded = FileAvailableOrCloud(bookPath)
	if !local || offloaded {
		t.Fatalf("expected local=true, offloaded=false; got local=%v offloaded=%v", local, offloaded)
	}
}

func TestStringForSQLiteSanitization(t *testing.T) {
	if got := StringForSQLite(""); got != "" {
		t.Fatalf("expected empty output, got %q", got)
	}
	if got := StringForSQLite(`"vedic" * ritual:1`); got != `"vedic"* "ritual1"*` {
		t.Fatalf("unexpected sanitized FTS query: %q", got)
	}
	if got := StringForSQLite(`-excluded`); got != `NOT "excluded"*` {
		t.Fatalf("unexpected negated FTS query: %q", got)
	}
}

func TestStringForSQLiteEdgeCases(t *testing.T) {
	if got := StringForSQLite(`AND OR NOT ***`); got != "" {
		t.Fatalf("expected empty query for operator/punctuation-only input, got %q", got)
	}
	if got := StringForSQLite(`yoga AND meditation`); got != `"yoga"* AND "meditation"*` {
		t.Fatalf("unexpected boolean AND query: %q", got)
	}
}
