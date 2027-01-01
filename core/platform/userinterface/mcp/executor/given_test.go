package executor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/userinterface/mcp/executor"
)

func TestGivenRefusesAnInputGivenEmptyAndNotOneThatIsOmitted(t *testing.T) {
	cases := map[string]struct {
		inputs string
		named  string
	}{
		"empty":      {`{"gavelspace":""}`, "gavelspace"},
		"blank":      {`{"gavelspace":"  \t"}`, "gavelspace"},
		"the first":  {`{"project":"","gavelspace":""}`, "gavelspace"},
		"not a text": {`{"limit":0,"gavelspace":""}`, "gavelspace"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			var given executor.Given

			require.NoError(t, given.Read([]byte(each.inputs)))

			refusal := given.Refusal()
			require.NotEmpty(t, refusal)
			assert.Contains(t, refusal, "'"+each.named+"' is empty")
			assert.Contains(t, refusal, "omit it")
		})
	}

	for name, inputs := range map[string]string{"omitted": `{}`, "given": `{"gavelspace":"/work"}`} {
		t.Run(name, func(t *testing.T) {
			var given executor.Given

			require.NoError(t, given.Read([]byte(inputs)))

			assert.Empty(t, given.Refusal())
		})
	}
}

func TestGivenIsNotReadFromInputsThatAreNotAnObject(t *testing.T) {
	var given executor.Given

	assert.Error(t, given.Read([]byte(`[`)))
}

func TestGivenRefusesOnlyTheInputsItIsAskedAbout(t *testing.T) {
	var given executor.Given
	require.NoError(t, given.Read([]byte(`{"config":"","gavelspace":""}`)))

	assert.Empty(t, given.RefusalOf("from"))
	assert.Empty(t, given.RefusalOf())
	assert.Contains(t, given.RefusalOf("config", "gavelspace"), "'config' is empty")
	assert.Contains(t, given.RefusalOf("gavelspace"), "'gavelspace' is empty")
}
