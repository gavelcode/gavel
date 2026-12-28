package judgeworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func TestServerJudgesOnlyAFullRunThatRecordsAndHasAServer(t *testing.T) {
	assert.True(t, judgeworkspace.Options{}.ServerJudges(true))
	assert.False(t, judgeworkspace.Options{}.ServerJudges(false), "no server to ask")
	assert.False(t, judgeworkspace.Options{NoBaselineUpdate: true}.ServerJudges(true), "a run that records nothing stays local")
	assert.False(t, judgeworkspace.Options{Quick: true}.ServerJudges(true), "a quick run stays local")
	assert.False(t, judgeworkspace.Options{PartOfTheProject: true}.ServerJudges(true), "a run over part of the project records nothing, so it stays local")
}
