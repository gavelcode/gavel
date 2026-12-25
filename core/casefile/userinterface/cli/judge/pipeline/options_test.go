package pipeline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/userinterface/cli/judge/pipeline"
)

func TestServerJudgesOnlyAFullRunThatRecordsAndHasAServer(t *testing.T) {
	assert.True(t, pipeline.Options{}.ServerJudges(true))
	assert.False(t, pipeline.Options{}.ServerJudges(false), "no server to ask")
	assert.False(t, pipeline.Options{NoBaselineUpdate: true}.ServerJudges(true), "a run that records nothing stays local")
	assert.False(t, pipeline.Options{Quick: true}.ServerJudges(true), "a quick run stays local")
	assert.False(t, pipeline.Options{PartOfTheProject: true}.ServerJudges(true), "a run over part of the project records nothing, so it stays local")
}
