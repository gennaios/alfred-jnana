package util

import "testing"

func TestStringForSQLite(t *testing.T) {
	if got := StringForSQLite(""); got != "" {
		t.Fatalf("expected empty query to return empty string, got %q", got)
	}
	if got := StringForSQLite("   "); got != "" {
		t.Fatalf("expected whitespace query to return empty string, got %q", got)
	}
	if got := StringForSQLite("intro"); got != `"intro"*` {
		t.Fatalf("unexpected query output: %q", got)
	}
	if got := StringForSQLite(`foo"bar:baz`); got != `"foobarbaz"*` {
		t.Fatalf("expected sanitized FTS token, got %q", got)
	}
}
