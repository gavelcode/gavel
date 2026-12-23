package valueobjects_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestNewProjectRef(t *testing.T) {
	validID := projectvo.NewProjectID(uuid.New())

	tests := []struct {
		name          string
		id            projectvo.ProjectID
		targetPattern projectvo.TargetPattern
		wantError     bool
	}{
		{name: "valid", id: validID, targetPattern: mustTargetPattern(t, "//src/...")},
		{name: "zero project id rejected", id: projectvo.ProjectID{}, targetPattern: mustTargetPattern(t, "//src/..."), wantError: true},
		{name: "zero target pattern rejected", id: validID, targetPattern: projectvo.TargetPattern{}, wantError: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			ref, err := gavelspacevo.NewProjectRef(tcase.id, tcase.targetPattern)

			if tcase.wantError {
				require.Error(t, err)
				assert.ErrorIs(t, err, gavelspacevo.ErrInvalidGavelspace)
				return
			}

			require.NoError(t, err)
			assert.True(t, tcase.id.Equal(ref.ID()))
			assert.Equal(t, tcase.targetPattern.String(), ref.TargetPattern())
		})
	}
}

func mustTargetPattern(t *testing.T, value string) projectvo.TargetPattern {
	t.Helper()
	pattern, err := projectvo.NewTargetPattern(value)
	require.NoError(t, err)
	return pattern
}
