package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func TestRecordedIsCompleteAndKeepsWhatWasSeen(t *testing.T) {
	seen := quality("q1").OfAnIncompleteAnalysis()

	recorded := seen.Recorded()

	assert.True(t, recorded.IsComplete())
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}}, recorded.Findings().BySubtype())
	assert.False(t, seen.IsComplete())
	assert.Equal(t, standing.Standing{}, standing.Standing{}.Recorded())
}
