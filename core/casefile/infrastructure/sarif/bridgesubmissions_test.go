package sarif_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

const submissionDoc = `{"runs":[{"tool":{"driver":{"name":"todo"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"tool crashed"}}]}]}]}`

func TestBridgeSubmissions_ContractProblemsAreTheOnesOfTheBridgeContract(t *testing.T) {
	submissions := sarif.NewBridgeSubmissions()

	assert.Empty(t, submissions.ContractProblems([]byte(submissionDoc)))
	assert.Equal(t, sarif.ValidateBridgeSubmission([]byte("{nope")), submissions.ContractProblems([]byte("{nope")))
}

func TestBridgeSubmissions_MarkAsBridgeTagsEveryRunWithTheBridge(t *testing.T) {
	marked, err := sarif.NewBridgeSubmissions().MarkAsBridge([]byte(submissionDoc), "todo")

	require.NoError(t, err)
	assert.Contains(t, string(marked), `"provenance":"bridge"`)
	assert.Contains(t, string(marked), `"bridge":"todo"`)
	assert.Contains(t, string(marked), `"guaranteed":false`)
}

func TestBridgeSubmissions_MarkAsBridgeRefusesWhatIsNotSARIF(t *testing.T) {
	_, err := sarif.NewBridgeSubmissions().MarkAsBridge([]byte("{nope"), "todo")

	require.Error(t, err)
}

func TestBridgeSubmissions_ToolFailuresCarryTheReasonOfAnUnsuccessfulInvocation(t *testing.T) {
	failures, err := sarif.NewBridgeSubmissions().ToolFailures([]byte(submissionDoc))

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Contains(t, failures[0].Reason, "tool crashed")
}
