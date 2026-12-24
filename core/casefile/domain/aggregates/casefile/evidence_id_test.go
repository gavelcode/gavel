package casefile_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func TestNewEvidenceIDWrapsUUID(t *testing.T) {
	u := uuid.New()
	id := casefileagg.NewEvidenceID(u)

	assert.Equal(t, u, id.UUID())
	assert.Equal(t, u.String(), id.String())
}

func TestEvidenceIDEqualByUnderlyingUUID(t *testing.T) {
	u := uuid.New()
	a := casefileagg.NewEvidenceID(u)
	b := casefileagg.NewEvidenceID(u)
	assert.True(t, a.Equal(b))
	assert.False(t, a.Equal(casefileagg.NewEvidenceID(uuid.New())))
}

func TestParseEvidenceIDAcceptsCanonicalUUID(t *testing.T) {
	u := uuid.New()
	id, err := casefileagg.ParseEvidenceID(u.String())
	require.NoError(t, err)
	assert.Equal(t, u, id.UUID())
}

func TestParseEvidenceIDRejectsNonUUID(t *testing.T) {
	for _, raw := range []string{"", "   ", "evid-1", "garbage", uuid.Nil.String()} {
		_, err := casefileagg.ParseEvidenceID(raw)
		require.Error(t, err)
		assert.ErrorIs(t, err, evidence.ErrInvalidEvidence)
	}
}
