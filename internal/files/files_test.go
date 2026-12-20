package files

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetCreators(t *testing.T) {
	got := GetCreators("Doe, John; Smith, Jane PhD")
	assert.NotEmpty(t, got)
	assert.Contains(t, got, "John Doe")
	assert.Contains(t, got, "Jane Smith")
}

func TestNullStr(t *testing.T) {
	empty := nullStr("")
	assert.False(t, empty.Valid)

	nonEmpty := nullStr("Test Title")
	assert.True(t, nonEmpty.Valid)
	assert.Equal(t, "Test Title", nonEmpty.String)
}
