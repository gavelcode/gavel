package projecttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

var Moment = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)

func AdoptLanguages(tb testing.TB, project *aggregates.Project, languages []language.Language, at time.Time) {
	tb.Helper()
	_, err := project.AdoptLanguages(languages, at)
	require.NoError(tb, err)
}

func EnforceGate(tb testing.TB, project *aggregates.Project, policy gatepolicy.Policy, at time.Time) bool {
	tb.Helper()
	changed, err := project.EnforceGate(policy, at)
	require.NoError(tb, err)
	return changed
}

func Key(tb testing.TB, value string) valueobjects.Key {
	tb.Helper()
	key, err := valueobjects.NewKey(value)
	require.NoError(tb, err)
	return key
}

func Name(tb testing.TB, value string) valueobjects.Name {
	tb.Helper()
	name, err := valueobjects.NewName(value)
	require.NoError(tb, err)
	return name
}

func TargetPattern(tb testing.TB, value string) valueobjects.TargetPattern {
	tb.Helper()
	pattern, err := valueobjects.NewTargetPattern(value)
	require.NoError(tb, err)
	return pattern
}

func Number(value float64) *float64 { return &value }

func Count(value int) *int { return &value }
