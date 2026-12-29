package preparegate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeSource struct {
	gates  map[string]sendtoserver.Gate
	errs   map[string]error
	called []string
}

func (f *fakeSource) PublishedGate(_ context.Context, projectKey string) (sendtoserver.Gate, error) {
	f.called = append(f.called, projectKey)
	if err := f.errs[projectKey]; err != nil {
		return sendtoserver.Gate{}, err
	}
	return f.gates[projectKey], nil
}

type enforcement struct {
	projectID string
	gate      sendtoserver.Gate
}

type fakeProjects struct {
	enforced []enforcement
	err      error
}

func (f *fakeProjects) Enforce(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID, gate sendtoserver.Gate) error {
	if f.err != nil {
		return f.err
	}
	f.enforced = append(f.enforced, enforcement{projectID: projectID.String(), gate: gate})
	return nil
}

func command(t *testing.T, keys ...string) (preparegate.Command, map[string]string) {
	t.Helper()
	ids := map[string]string{}
	inputs := make([]preparegate.ProjectInput, 0, len(keys))
	for _, key := range keys {
		ids[key] = uuid.NewString()
		inputs = append(inputs, preparegate.ProjectInput{ID: ids[key], Key: key, Name: "name-" + key})
	}
	cmd, err := preparegate.NewCommand(testTenant, inputs)
	require.NoError(t, err)
	return cmd, ids
}

var serverGate = sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "code_quality", Strategy: "zero_tolerance"}}}

func TestExecuteEnforcesTheGateTheServerStores(t *testing.T) {
	cmd, ids := command(t, "core")
	source := &fakeSource{gates: map[string]sendtoserver.Gate{"core": serverGate}}
	projects := &fakeProjects{}

	result, err := preparegate.NewHandler(source, projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []enforcement{{projectID: ids["core"], gate: serverGate}}, projects.enforced)
	assert.Equal(t, []preparegate.ProjectGate{{ProjectName: "name-core", From: preparegate.FromServer, Rules: len(serverGate.Rules)}}, result.Gates)
}

func TestExecuteKeepsTheGateOfGavelYamlWhenTheServerHasNone(t *testing.T) {
	cmd, _ := command(t, "core")
	source := &fakeSource{gates: map[string]sendtoserver.Gate{"core": {}}}
	projects := &fakeProjects{}

	result, err := preparegate.NewHandler(source, projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, projects.enforced)
	assert.Equal(t, preparegate.FromGavelYaml, result.Gates[0].From)
}

func TestExecuteJudgesWithTheEmptyGateAnAdministratorLeftOnTheServer(t *testing.T) {
	cmd, ids := command(t, "core")
	emptied := sendtoserver.Gate{Decided: true}
	source := &fakeSource{gates: map[string]sendtoserver.Gate{"core": emptied}}
	projects := &fakeProjects{}

	result, err := preparegate.NewHandler(source, projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []enforcement{{projectID: ids["core"], gate: emptied}}, projects.enforced)
	assert.Equal(t, preparegate.FromServer, result.Gates[0].From)
}

func TestExecuteKeepsTheGateOfGavelYamlWhenTheProjectIsNotOnTheServer(t *testing.T) {
	cmd, _ := command(t, "core")
	source := &fakeSource{errs: map[string]error{"core": preparegate.ErrProjectNotOnServer}}
	projects := &fakeProjects{}

	result, err := preparegate.NewHandler(source, projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Empty(t, projects.enforced)
	assert.Equal(t, preparegate.FromGavelYaml, result.Gates[0].From)
}

func TestExecuteFailsWhenTheServerCannotAnswerInsteadOfFallingBackToGavelYaml(t *testing.T) {
	cmd, _ := command(t, "core")
	boom := errors.New("status 502")
	source := &fakeSource{errs: map[string]error{"core": boom}}
	projects := &fakeProjects{}

	_, err := preparegate.NewHandler(source, projects).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "project name-core")
	assert.Empty(t, projects.enforced)
}

func TestExecuteFailsWhenTheGateCannotBeEnforced(t *testing.T) {
	cmd, _ := command(t, "core")
	boom := errors.New("invalid rule")
	source := &fakeSource{gates: map[string]sendtoserver.Gate{"core": serverGate}}

	_, err := preparegate.NewHandler(source, &fakeProjects{err: boom}).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "project name-core")
}

func TestExecuteDecidesEveryProjectOnItsOwn(t *testing.T) {
	cmd, ids := command(t, "core", "web", "tools")
	source := &fakeSource{
		gates: map[string]sendtoserver.Gate{"core": serverGate, "web": {}},
		errs:  map[string]error{"tools": preparegate.ErrProjectNotOnServer},
	}
	projects := &fakeProjects{}

	result, err := preparegate.NewHandler(source, projects).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, []string{"core", "web", "tools"}, source.called)
	require.Len(t, projects.enforced, 1)
	assert.Equal(t, ids["core"], projects.enforced[0].projectID)
	assert.Equal(t, []preparegate.ProjectGate{
		{ProjectName: "name-core", From: preparegate.FromServer, Rules: 1},
		{ProjectName: "name-web", From: preparegate.FromGavelYaml},
		{ProjectName: "name-tools", From: preparegate.FromGavelYaml},
	}, result.Gates)
}

func TestNewHandlerPanicsWithoutItsCollaborators(t *testing.T) {
	assert.Panics(t, func() { preparegate.NewHandler(nil, &fakeProjects{}) })
	assert.Panics(t, func() { preparegate.NewHandler(&fakeSource{}, nil) })
}

func TestNewCommandRefusesWhatIsNotAnId(t *testing.T) {
	valid := preparegate.ProjectInput{ID: uuid.NewString(), Key: "core", Name: "core"}
	tests := map[string]struct {
		tenant   string
		projects []preparegate.ProjectInput
		message  string
	}{
		"a tenant that is not a uuid":  {tenant: "not-a-uuid", projects: []preparegate.ProjectInput{valid}, message: "tenant id"},
		"no tenant":                    {tenant: " ", projects: []preparegate.ProjectInput{valid}, message: "tenantID"},
		"no project":                   {tenant: testTenant, message: "at least one project"},
		"a project without a name":     {tenant: testTenant, projects: []preparegate.ProjectInput{{ID: valid.ID, Key: "core"}}, message: "name"},
		"a project without a key":      {tenant: testTenant, projects: []preparegate.ProjectInput{{ID: valid.ID, Name: "core"}}, message: "key"},
		"a project id that is not one": {tenant: testTenant, projects: []preparegate.ProjectInput{{ID: "x", Key: "core", Name: "core"}}, message: "id of project core"},
	}
	for name, testCase := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := preparegate.NewCommand(testCase.tenant, testCase.projects)

			require.ErrorIs(t, err, preparegate.ErrInvalidCommand)
			assert.Contains(t, err.Error(), testCase.message)
		})
	}
}
