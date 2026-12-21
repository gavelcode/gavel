package gavelspacetest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
)

func ID(tb testing.TB, value string) valueobjects.GavelspaceID {
	tb.Helper()
	id, err := valueobjects.NewGavelspaceID(value)
	require.NoError(tb, err)
	return id
}
