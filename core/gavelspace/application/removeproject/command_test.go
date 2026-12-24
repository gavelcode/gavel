package removeproject_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/removeproject"
)

func TestNewCommand(t *testing.T) {
	tests := []struct {
		name           string
		gavelspaceName string
		projectID      string
		wantErr        bool
	}{
		{name: "valid", gavelspaceName: "monorepo", projectID: testProject},
		{name: "empty gavelspace name rejected", gavelspaceName: "", projectID: testProject, wantErr: true},
		{name: "blank gavelspace name rejected", gavelspaceName: "   ", projectID: testProject, wantErr: true},
		{name: "empty project id rejected", gavelspaceName: "monorepo", projectID: "", wantErr: true},
		{name: "blank project id rejected", gavelspaceName: "monorepo", projectID: "   ", wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := removeproject.NewCommand(testTenant, testCase.gavelspaceName, testCase.projectID)

			if testCase.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, removeproject.ErrInvalidCommand)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, testCase.gavelspaceName, cmd.GavelspaceID().String())
			assert.Equal(t, testCase.projectID, cmd.ProjectID().String())
		})
	}
}

func TestNewCommandNamesTheProjectWhenItIsNotAnId(t *testing.T) {
	_, err := removeproject.NewCommand(testTenant, "monorepo", "not-a-uuid")

	require.ErrorIs(t, err, removeproject.ErrInvalidCommand)
	assert.ErrorContains(t, err, "project id")
}

func TestNewCommandNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := removeproject.NewCommand("not-a-uuid", "monorepo", testProject)

	require.ErrorIs(t, err, removeproject.ErrInvalidCommand)
	assert.ErrorContains(t, err, "tenant id")
}

func TestNewCommandRejectsEmptyTenant(t *testing.T) {
	_, err := removeproject.NewCommand("", "monorepo", testProject)
	require.Error(t, err)
	assert.ErrorIs(t, err, removeproject.ErrInvalidCommand)
}

const testProject = "33333333-3333-3333-3333-333333333333"
