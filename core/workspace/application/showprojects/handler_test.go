package showprojects_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/openworkspace"
	"github.com/usegavel/gavel/core/workspace/application/showprojects"
)

var (
	someTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	coreID     = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	webID      = projectvo.NewProjectID(uuid.MustParse("44444444-4444-4444-4444-444444444444"))
)

type fakeOpener struct {
	view  loaddeclaration.WorkspaceView
	err   error
	query openworkspace.Query
}

func (f *fakeOpener) Execute(_ context.Context, query openworkspace.Query) (openworkspace.Result, error) {
	f.query = query
	return openworkspace.Result{View: f.view}, f.err
}

type fakeBaselines struct {
	counts map[string]showprojects.Counts
	errs   map[string]error
	asked  []string
}

func (f *fakeBaselines) CountsOf(_ context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (showprojects.Counts, error) {
	f.asked = append(f.asked, tenantID.String()+"/"+projectID.String())
	if err := f.errs[projectID.String()]; err != nil {
		return showprojects.Counts{}, err
	}
	return f.counts[projectID.String()], nil
}

func twoProjects() loaddeclaration.WorkspaceView {
	return loaddeclaration.WorkspaceView{
		TenantID:        someTenant.String(),
		DeclarationName: "mono",
		ServerURL:       "https://gavel.example",
		Projects: []loaddeclaration.ProjectView{
			{ID: coreID.String(), Name: "core"},
			{ID: webID.String(), Name: "web"},
		},
	}
}

func run(t *testing.T, opener *fakeOpener, baselines *fakeBaselines, opts ...showprojects.QueryOption) (showprojects.Result, error) {
	t.Helper()
	query, err := showprojects.NewQuery("/repo", opts...)
	require.NoError(t, err)
	result, err := showprojects.NewHandler(opener, baselines).Execute(context.Background(), query)
	if err != nil {
		return showprojects.Result{}, fmt.Errorf("show the projects: %w", err)
	}
	return result, nil
}

func TestExecute_OpensTheWorkspaceWithWhatTheQueryCarries(t *testing.T) {
	opener := &fakeOpener{view: twoProjects()}

	_, err := run(t, opener, &fakeBaselines{}, showprojects.WithConfigPath("ci/gavel.yaml"), showprojects.WithServer("https://gavel.example", "token"))

	require.NoError(t, err)
	assert.Equal(t, "/repo", opener.query.Workspace())
	assert.Equal(t, "ci/gavel.yaml", opener.query.ConfigPath())
	assert.Equal(t, "https://gavel.example", opener.query.ServerAddress())
	assert.Equal(t, "token", opener.query.ServerToken())
	assert.False(t, opener.query.ToJudge())
}

func TestExecute_PairsEachProjectWithItsBaseline(t *testing.T) {
	baselines := &fakeBaselines{counts: map[string]showprojects.Counts{
		coreID.String(): {Findings: 2, Violations: 1, Known: true, FindingsKnown: true, ViolationsKnown: true},
	}}

	result, err := run(t, &fakeOpener{view: twoProjects()}, baselines)

	require.NoError(t, err)
	require.Len(t, result.Projects, 2)
	assert.Equal(t, "core", result.Projects[0].Project.Name)
	assert.Equal(t, showprojects.Counts{Findings: 2, Violations: 1, Known: true, FindingsKnown: true, ViolationsKnown: true}, result.Projects[0].Baseline.Counts)
	assert.Equal(t, "web", result.Projects[1].Project.Name)
	assert.False(t, result.Projects[1].Baseline.Counts.Known)
	assert.Equal(t, "mono", result.View.DeclarationName)
	assert.Equal(t, []string{someTenant.String() + "/" + coreID.String(), someTenant.String() + "/" + webID.String()}, baselines.asked)
}

func TestExecute_ABaselineThatCannotBeReadIsSaidForThatProjectAndTheOthersAreRead(t *testing.T) {
	baselines := &fakeBaselines{
		errs:   map[string]error{coreID.String(): errors.New("db down")},
		counts: map[string]showprojects.Counts{webID.String(): {Findings: 3, Known: true, FindingsKnown: true}},
	}

	result, err := run(t, &fakeOpener{view: twoProjects()}, baselines)

	require.NoError(t, err)
	assert.Equal(t, "db down", result.Projects[0].Baseline.Unreadable)
	assert.Equal(t, showprojects.Counts{}, result.Projects[0].Baseline.Counts)
	assert.Empty(t, result.Projects[1].Baseline.Unreadable)
	assert.Equal(t, 3, result.Projects[1].Baseline.Counts.Findings)
}

func TestResult_SaysWhichBaselinesCannotBeRead(t *testing.T) {
	baselines := &fakeBaselines{errs: map[string]error{coreID.String(): errors.New("db down")}}

	result, err := run(t, &fakeOpener{view: twoProjects()}, baselines)

	require.NoError(t, err)
	assert.Equal(t, []string{"core: db down"}, result.UnreadableBaselines())
}

func TestExecute_AnOpenerThatFailsFailsTheQuery(t *testing.T) {
	opened := errors.New("gavel.yaml not found")

	_, err := run(t, &fakeOpener{err: opened}, &fakeBaselines{})

	require.ErrorIs(t, err, opened)
	assert.Contains(t, err.Error(), opened.Error())
}

func TestExecute_AProjectWhoseIdCannotBeReadIsAnError(t *testing.T) {
	view := twoProjects()
	view.Projects[0].ID = "not-an-id"

	_, err := run(t, &fakeOpener{view: view}, &fakeBaselines{})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "core")
}

func TestNewQuery_RefusesAnEmptyWorkspace(t *testing.T) {
	_, err := showprojects.NewQuery("  ")

	require.ErrorIs(t, err, showprojects.ErrInvalidQuery)
}

func TestNewHandler_RefusesMissingCollaborators(t *testing.T) {
	assert.Panics(t, func() { showprojects.NewHandler(nil, &fakeBaselines{}) })
	assert.Panics(t, func() { showprojects.NewHandler(&fakeOpener{}, nil) })
}

func TestNewQuery_RefusesAConfigPathGivenEmpty(t *testing.T) {
	for _, path := range []string{"", "  "} {
		_, err := showprojects.NewQuery("/repo", showprojects.WithGivenConfigPath(path))

		require.ErrorIs(t, err, showprojects.ErrInvalidQuery)
		assert.Contains(t, err.Error(), "config")
	}
}

func TestNewQuery_AConfigPathGivenIsCarried(t *testing.T) {
	query, err := showprojects.NewQuery("/repo", showprojects.WithGivenConfigPath("ci/gavel.yaml"))

	require.NoError(t, err)
	assert.Equal(t, "ci/gavel.yaml", query.ConfigPath())
}
