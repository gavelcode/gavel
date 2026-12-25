package tracking_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/tracking"
)

func TestIdentifierResultOnlyKnowsAsAlreadyThereWhatThePreviousRunHad(t *testing.T) {
	result := tracking.ClassifyIdentifiers([]string{"kept", "added"}, []string{"kept", "gone"})

	assert.True(t, result.WasAlreadyThere("kept"))
	assert.False(t, result.WasAlreadyThere("added"))
	assert.False(t, result.WasAlreadyThere("gone"))
	assert.False(t, result.WasAlreadyThere("never seen"))
}

func TestClassifyIdentifiers(t *testing.T) {
	tests := []struct {
		name              string
		current           []string
		previous          []string
		wantNewCount      int
		wantExistingCount int
		wantResolvedCount int
		wantNewIDs        map[string]bool
	}{
		{
			name:              "all new when no previous",
			current:           []string{"a", "b", "c"},
			previous:          nil,
			wantNewCount:      3,
			wantExistingCount: 0,
			wantResolvedCount: 0,
			wantNewIDs:        map[string]bool{"a": true, "b": true, "c": true},
		},
		{
			name:              "all new when previous empty",
			current:           []string{"a", "b"},
			previous:          []string{},
			wantNewCount:      2,
			wantExistingCount: 0,
			wantResolvedCount: 0,
			wantNewIDs:        map[string]bool{"a": true, "b": true},
		},
		{
			name:              "all resolved when current empty",
			current:           []string{},
			previous:          []string{"a", "b", "c"},
			wantNewCount:      0,
			wantExistingCount: 0,
			wantResolvedCount: 3,
			wantNewIDs:        map[string]bool{},
		},
		{
			name:              "all existing when identical",
			current:           []string{"a", "b", "c"},
			previous:          []string{"a", "b", "c"},
			wantNewCount:      0,
			wantExistingCount: 3,
			wantResolvedCount: 0,
			wantNewIDs:        map[string]bool{},
		},
		{
			name:              "mixed partition",
			current:           []string{"a", "c", "e", "f"},
			previous:          []string{"a", "b", "c", "d", "e"},
			wantNewCount:      1,
			wantExistingCount: 3,
			wantResolvedCount: 2,
			wantNewIDs:        map[string]bool{"f": true},
		},
		{
			name:              "both nil yields empty",
			current:           nil,
			previous:          nil,
			wantNewCount:      0,
			wantExistingCount: 0,
			wantResolvedCount: 0,
			wantNewIDs:        map[string]bool{},
		},
		{
			name:              "duplicate current ids are deduplicated as a set",
			current:           []string{"a", "b", "a"},
			previous:          []string{"a"},
			wantNewCount:      1,
			wantExistingCount: 1,
			wantResolvedCount: 0,
			wantNewIDs:        map[string]bool{"b": true},
		},
		{
			name:              "repeated existing id counts once and is never new",
			current:           []string{"a", "a", "a"},
			previous:          []string{"a"},
			wantNewCount:      0,
			wantExistingCount: 1,
			wantResolvedCount: 0,
			wantNewIDs:        map[string]bool{},
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			result := tracking.ClassifyIdentifiers(tcase.current, tcase.previous)

			assert.Equal(t, tcase.wantNewCount, result.NewCount())
			assert.Equal(t, tcase.wantExistingCount, result.ExistingCount())
			assert.Equal(t, tcase.wantResolvedCount, result.ResolvedCount())
			assert.Equal(t, tcase.wantNewIDs, result.NewIdentifiers())
		})
	}
}

func TestIdentifierClassificationDefensiveCopy(t *testing.T) {
	result := tracking.ClassifyIdentifiers([]string{"a", "b"}, nil)

	ids := result.NewIdentifiers()
	ids["injected"] = true

	assert.False(t, result.NewIdentifiers()["injected"])
}

func TestWithoutResolvedKeepsWhatIsNewAndExistingAndCountsNoResolved(t *testing.T) {
	identifiers := tracking.ClassifyIdentifiers([]string{"kept", "added"}, []string{"kept", "gone"})

	cleared := identifiers.WithoutResolved()
	assert.Zero(t, cleared.ResolvedCount())
	assert.Equal(t, 1, cleared.NewCount())
	assert.Equal(t, 1, cleared.ExistingCount())
	assert.True(t, cleared.WasAlreadyThere("kept"))
	assert.Equal(t, 1, identifiers.ResolvedCount())
}
