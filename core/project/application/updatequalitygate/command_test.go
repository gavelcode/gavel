package updatequalitygate_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
)

var projectID = uuid.NewString()

func TestNewCommand(t *testing.T) {
	tests := []struct {
		name      string
		projectID string
		input     gateinput.Input
		wantErr   bool
	}{
		{name: "valid empty gate", projectID: projectID, input: gateinput.Input{}},
		{
			name:      "valid with rule",
			projectID: projectID,
			input: gateinput.Input{Rules: []gateinput.RuleInput{{
				Subtype:  "code_quality",
				Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance},
			}}},
		},
		{name: "empty project id rejected", projectID: "", wantErr: true},
		{name: "blank project id rejected", projectID: "   ", wantErr: true},
		{
			name:      "a gate the input cannot build is rejected",
			projectID: projectID,
			input: gateinput.Input{Rules: []gateinput.RuleInput{{
				Subtype:  "coverage",
				Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeMinPercentage},
			}}},
			wantErr: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := updatequalitygate.NewCommand(testTenant.String(), testCase.projectID, testCase.input)

			if testCase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, updatequalitygate.ErrInvalidCommand)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.projectID, cmd.ProjectID().String())
			assert.Equal(t, len(testCase.input.Rules), len(cmd.GatePolicy().Rules()))
		})
	}
}
