package declaredproject_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
)

func TestStarterToolsOfALanguageWithLayersAreAllItsTools(t *testing.T) {
	available := []string{"golangci-lint", "archtest", "dddcheck"}

	assert.Equal(t, available, declaredproject.ToolCandidates(available).ForStarter(true))
}

func TestStarterToolsOfALanguageWithoutLayersLeaveOutThoseThatReadTheArchitectureFile(t *testing.T) {
	available := []string{"golangci-lint", "archtest", "dddcheck", "gofmt"}

	assert.Equal(t, []string{"golangci-lint", "gofmt"}, declaredproject.ToolCandidates(available).ForStarter(false))
}

func TestStarterToolsOfALanguageWithoutLayersAndOnlyThoseToolsAreNone(t *testing.T) {
	assert.Empty(t, declaredproject.ToolCandidates([]string{"archtest"}).ForStarter(false))
}

func TestStarterToolsDoNotShareMemoryWithWhatWasGiven(t *testing.T) {
	available := []string{"golangci-lint"}

	declaredproject.ToolCandidates(available).ForStarter(true)[0] = "tampered"

	assert.Equal(t, []string{"golangci-lint"}, available)
}
