package projecttest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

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
