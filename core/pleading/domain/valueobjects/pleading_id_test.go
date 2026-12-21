package valueobjects_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
)

func TestNewPleadingIDWrapsUUID(t *testing.T) {
	u := uuid.New()
	id := valueobjects.NewPleadingID(u)

	assert.Equal(t, u, id.UUID())
	assert.Equal(t, u.String(), id.String())
}

func TestPleadingIDEqualByUnderlyingUUID(t *testing.T) {
	u := uuid.New()
	a := valueobjects.NewPleadingID(u)
	b := valueobjects.NewPleadingID(u)
	assert.True(t, a.Equal(b))
	assert.False(t, a.Equal(valueobjects.NewPleadingID(uuid.New())))
}

func TestParsePleadingIDAcceptsCanonicalUUID(t *testing.T) {
	u := uuid.New()
	id, err := valueobjects.ParsePleadingID(u.String())
	require.NoError(t, err)
	assert.Equal(t, u, id.UUID())
}

func TestParsePleadingIDRejectsNonUUID(t *testing.T) {
	for _, raw := range []string{"", "   ", "p-1", "garbage", uuid.Nil.String()} {
		_, err := valueobjects.ParsePleadingID(raw)
		require.Error(t, err)
		assert.ErrorIs(t, err, valueobjects.ErrInvalidPleading)
	}
}
