package valueobjects_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewProjectIDWrapsUUID(t *testing.T) {
	u := uuid.New()
	id := valueobjects.NewProjectID(u)

	assert.Equal(t, u, id.UUID())
	assert.Equal(t, u.String(), id.String())
}

func TestProjectIDEqualByUnderlyingUUID(t *testing.T) {
	u := uuid.New()
	a := valueobjects.NewProjectID(u)
	b := valueobjects.NewProjectID(u)
	assert.True(t, a.Equal(b))

	c := valueobjects.NewProjectID(uuid.New())
	assert.False(t, a.Equal(c))
}

func TestParseProjectIDAcceptsCanonicalUUID(t *testing.T) {
	u := uuid.New()
	id, err := valueobjects.ParseProjectID(u.String())
	require.NoError(t, err)
	assert.Equal(t, u, id.UUID())
}

func TestParseProjectIDRejectsNonUUID(t *testing.T) {
	for _, raw := range []string{"", "   ", "not-a-uuid", "proj-1", "550e8400-e29b-41d4-a716", uuid.Nil.String()} {
		_, err := valueobjects.ParseProjectID(raw)
		require.Error(t, err)
		assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	}
}

func TestProjectIDIsZero(t *testing.T) {
	assert.True(t, valueobjects.ProjectID{}.IsZero())
	assert.True(t, valueobjects.NewProjectID(uuid.Nil).IsZero())
	assert.False(t, valueobjects.NewProjectID(uuid.New()).IsZero())
}
