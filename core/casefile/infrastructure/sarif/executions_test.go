package sarif_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

func TestParseToolExecutionsFailure(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"56 compile errors prevented analysis"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "golangci-lint", failures[0].Tool)
	assert.Contains(t, failures[0].Reason, "56 compile errors")
}

func TestParseToolExecutionsSuccess(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"ruff"}},"results":[],"invocations":[{"executionSuccessful":true}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	assert.Empty(t, failures)
}

func TestParseToolExecutionsDegradedOnSuccessfulWarning(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"ErrorProne"}},"results":[],"invocations":[{"executionSuccessful":true,"toolExecutionNotifications":[{"level":"warning","message":{"text":"13 javac compilation error(s) prevented complete Error Prone analysis; results are incomplete"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.True(t, failures[0].Degraded,
		"a successful run carrying a warning-level notification is incomplete, not failed, and must not gate the verdict")
	assert.Contains(t, failures[0].Reason, "results are incomplete")
}

func TestParseToolExecutionsHardFailureIsNotDegraded(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"ErrorProne"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"level":"error","message":{"text":"Error Prone could not run javac"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.False(t, failures[0].Degraded)
}

func TestParseToolExecutionsNoInvocations(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	assert.Empty(t, failures)
}

func TestParseToolExecutionsFailureWithoutNotifications(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"eslint"}},"results":[],"invocations":[{"executionSuccessful":false}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.NotEmpty(t, failures[0].Reason)
}

func TestParseToolExecutionsIgnoresConfigurationOnlyNotifications(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"PMD"}},"results":[],"invocations":[{"executionSuccessful":false,"toolConfigurationNotifications":[{"message":{"text":"No packages or classes specified"}}],"toolExecutionNotifications":[]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	assert.Empty(t, failures)
}

func TestParseToolExecutionsFailsOnErrorLevelConfigurationNotification(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":false,"toolConfigurationNotifications":[{"level":"error","message":{"text":"ruleset failed to load"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "pmd", failures[0].Tool)
	assert.Contains(t, failures[0].Reason, "ruleset failed to load")
}

func TestParseToolExecutionsIgnoresWarningLevelConfigurationNotification(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"PMD"}},"results":[],"invocations":[{"executionSuccessful":false,"toolConfigurationNotifications":[{"level":"warning","message":{"text":"rule needs configuration"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	assert.Empty(t, failures)
}

func TestParseToolExecutionsSurfacesConfigurationReasonAlongsideExecution(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"analysis aborted"}}],"toolConfigurationNotifications":[{"level":"error","message":{"text":"invalid ruleset path"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Contains(t, failures[0].Reason, "analysis aborted")
	assert.Contains(t, failures[0].Reason, "invalid ruleset path")
}

func TestParseToolExecutionsEmptyData(t *testing.T) {
	failures, err := sarif.NewParser().ParseToolExecutions(nil)

	require.NoError(t, err)
	assert.Empty(t, failures)
}

func TestParseToolExecutionsInvalidJSON(t *testing.T) {
	failures, err := sarif.NewParser().ParseToolExecutions([]byte(`{not valid sarif`))

	require.Error(t, err)
	require.ErrorIs(t, err, sarif.ErrDecodeSARIF)
	assert.Nil(t, failures)
}

func TestParseToolExecutionsMissingToolNameFallsBackToUnknown(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"  "}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"boom"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "unknown", failures[0].Tool)
}

func TestParseToolExecutionsBlankNotificationTextFallsBackToDefault(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"   "}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "analyzer reported an unsuccessful run", failures[0].Reason)
}

func manyNotifications(level string, count int) string {
	var notes []string
	for i := 1; i <= count; i++ {
		notes = append(notes, fmt.Sprintf(`{"level":%q,"message":{"text":"problem %d"}}`, level, i))
	}
	return strings.Join(notes, ",")
}

func TestParseToolExecutionsNamesTheFirstThreeNotificationsOfAFailure(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"archtest"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[` + manyNotifications("error", 5) + `]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "problem 1; problem 2; problem 3 and 2 more", failures[0].Reason)
}

func TestParseToolExecutionsNamesTheFirstThreeWarningsOfADegradedRun(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"ErrorProne"}},"results":[],"invocations":[{"executionSuccessful":true,"toolExecutionNotifications":[` + manyNotifications("warning", 4) + `]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "problem 1; problem 2; problem 3 and 1 more", failures[0].Reason)
}

func TestParseToolExecutionsCountsEqualNotificationsOnce(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"archtest"}},"results":[],"invocations":[{"executionSuccessful":false,"toolExecutionNotifications":[{"message":{"text":"same"}},{"message":{"text":"same"}},{"message":{"text":"same"}},{"message":{"text":"same"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "same", failures[0].Reason)
}

func degradedAfterSuccessfulRunWith(t *testing.T, notification string) []evidencedto.ToolFailure {
	t.Helper()
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"ErrorProne"}},"results":[],"invocations":[{"executionSuccessful":true,"toolExecutionNotifications":[` + notification + `]}]}]}`)
	failures, err := sarif.NewParser().ParseToolExecutions(data)
	require.NoError(t, err)
	return failures
}

func TestParseToolExecutionsDegradedOnSuccessfulErrorNotification(t *testing.T) {
	failures := degradedAfterSuccessfulRunWith(t, `{"level":"error","message":{"text":"javac failed on 3 files"}}`)

	require.Len(t, failures, 1)
	assert.True(t, failures[0].Degraded)
	assert.Equal(t, "javac failed on 3 files", failures[0].Reason)
}

func TestParseToolExecutionsDegradedOnSuccessfulNotificationWithoutLevel(t *testing.T) {
	failures := degradedAfterSuccessfulRunWith(t, `{"message":{"text":"results are incomplete"}}`)

	require.Len(t, failures, 1)
	assert.True(t, failures[0].Degraded)
	assert.Equal(t, "results are incomplete", failures[0].Reason)
}

func TestParseToolExecutionsLevelsBelowWarningDoNotDegrade(t *testing.T) {
	for _, level := range []string{"note", "none"} {
		failures := degradedAfterSuccessfulRunWith(t, `{"level":"`+level+`","message":{"text":"fyi"}}`)

		assert.Empty(t, failures, level)
	}
}

func TestParseToolExecutionsDegradedNotificationWithoutTextGivesAGenericReason(t *testing.T) {
	for _, notification := range []string{`{"level":"error"}`, `{"level":"warning","message":{"text":"  "}}`, `{"message":{}}`} {
		failures := degradedAfterSuccessfulRunWith(t, notification)

		require.Len(t, failures, 1, notification)
		assert.True(t, failures[0].Degraded)
		assert.Equal(t, "analyzer reported a problem without describing it", failures[0].Reason)
	}
}

func TestParseToolExecutionsAnErrorOfConfigurationInASuccessfulRunMakesItIncomplete(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":true,"toolConfigurationNotifications":[{"level":"error","message":{"text":"ruleset failed to load"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "pmd", failures[0].Tool)
	assert.True(t, failures[0].Degraded)
	assert.Equal(t, "ruleset failed to load", failures[0].Reason)
}

func TestParseToolExecutionsAWarningOfConfigurationInASuccessfulRunStaysQuiet(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":true,"toolConfigurationNotifications":[{"level":"warning","message":{"text":"rule needs configuration"}},{"message":{"text":"no level"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	assert.Empty(t, failures)
}

func TestParseToolExecutionsAnErrorOfConfigurationWithoutTextGivesAGenericReason(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":true,"toolConfigurationNotifications":[{"level":"error"}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "analyzer reported a problem without describing it", failures[0].Reason)
}

func TestParseToolExecutionsTheReasonOfAnIncompleteRunNamesTheExecutionAndTheConfigurationErrors(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"pmd"}},"results":[],"invocations":[{"executionSuccessful":true,"toolExecutionNotifications":[{"level":"warning","message":{"text":"skipped 2 files"}}],"toolConfigurationNotifications":[{"level":"error","message":{"text":"invalid ruleset path"}}]}]}]}`)

	failures, err := sarif.NewParser().ParseToolExecutions(data)

	require.NoError(t, err)
	require.Len(t, failures, 1)
	assert.Equal(t, "skipped 2 files; invalid ruleset path", failures[0].Reason)
}
