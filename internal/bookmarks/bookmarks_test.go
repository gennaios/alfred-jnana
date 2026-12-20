package bookmarks

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBookmarksEqual(t *testing.T) {
	a := []*Bookmark{
		{
			ID:          1,
			FileID:      10,
			Title:       sql.NullString{String: "Chapter 1", Valid: true},
			Section:     sql.NullString{String: "Part I", Valid: true},
			Destination: "1",
		},
	}

	assert.False(t, bookmarksEqual(a, nil))
	assert.True(t, len(a) == 1)
}
