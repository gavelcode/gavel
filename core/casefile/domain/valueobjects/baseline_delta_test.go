package valueobjects_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
)

func TestNewBaselineDeltaExposesWhatChanged(t *testing.T) {
	previous := 80.0

	tests := []struct {
		name         string
		findings     int
		architecture int
		previous     *float64
		current      float64
	}{
		{name: "all fields", findings: 3, architecture: 2, previous: &previous, current: 85.5},
		{name: "no previous coverage", findings: 1, architecture: 0, previous: nil, current: 70},
		{name: "zero value shape", findings: 0, architecture: 0, previous: nil, current: 0},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			delta := valueobjects.NewBaselineDelta(tcase.findings, tcase.architecture, tcase.previous, tcase.current)

			assert.Equal(t, tcase.findings, delta.FindingsResolved())
			assert.Equal(t, tcase.architecture, delta.ArchResolved())
			assert.InDelta(t, tcase.current, delta.CurrentCoverage(), 0)
			got, ok := delta.PreviousCoverage()
			assert.Equal(t, tcase.previous != nil, ok)
			if tcase.previous != nil {
				assert.InDelta(t, *tcase.previous, got, 0)
			}
		})
	}
}

func TestBaselineDeltaIsImmuneToCallerMutation(t *testing.T) {
	previous := 80.0
	delta := valueobjects.NewBaselineDelta(0, 0, &previous, 90)

	previous = 10

	got, ok := delta.PreviousCoverage()
	assert.True(t, ok)
	assert.InDelta(t, 80.0, got, 0)
}
