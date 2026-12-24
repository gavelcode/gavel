package casefiletest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

func Source(tb testing.TB, name string) evidence.Source {
	tb.Helper()
	source, err := evidence.NewSource(name)
	require.NoError(tb, err)
	return source
}
