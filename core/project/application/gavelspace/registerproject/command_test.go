package registerproject_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gavelspace/registerproject"
)

const (
	testTenant  = "22222222-2222-2222-2222-222222222222"
	testProject = "33333333-3333-3333-3333-333333333333"
)

func TestNewCommandKeepsTheTypedIds(t *testing.T) {
	cmd, err := registerproject.NewCommand(testTenant, " alpha ", testProject)

	require.NoError(t, err)
	assert.Equal(t, testTenant, cmd.TenantID().String())
	assert.Equal(t, "alpha", cmd.GavelspaceID().String())
	assert.Equal(t, testProject, cmd.ProjectID().String())
}

func TestNewCommandRefusesWhatIsNotAnId(t *testing.T) {
	tests := []struct {
		name      string
		tenant    string
		gavelName string
		project   string
		words     string
	}{
		{name: "empty tenant", tenant: "", gavelName: "alpha", project: testProject, words: "tenantID"},
		{name: "tenant that is not an id", tenant: "not-a-uuid", gavelName: "alpha", project: testProject, words: "tenant id"},
		{name: "empty gavelspace name", tenant: testTenant, gavelName: "", project: testProject, words: "gavelspace name"},
		{name: "blank gavelspace name", tenant: testTenant, gavelName: "   ", project: testProject, words: "gavelspace name"},
		{name: "gavelspace name with a line break", tenant: testTenant, gavelName: "al\npha", project: testProject, words: "gavelspace name"},
		{name: "gavelspace name of two dots", tenant: testTenant, gavelName: "..", project: testProject, words: "gavelspace name"},
		{name: "gavelspace name too long", tenant: testTenant, gavelName: strings.Repeat("a", 101), project: testProject, words: "gavelspace name"},
		{name: "empty project", tenant: testTenant, gavelName: "alpha", project: "", words: "project_id"},
		{name: "project that is not an id", tenant: testTenant, gavelName: "alpha", project: "not-a-uuid", words: "project id"},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := registerproject.NewCommand(tcase.tenant, tcase.gavelName, tcase.project)

			require.ErrorIs(t, err, registerproject.ErrInvalidCommand)
			assert.ErrorContains(t, err, tcase.words)
		})
	}
}
