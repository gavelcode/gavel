package judgeworkspace_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	coreProjectID = "33333333-3333-3333-3333-333333333333"
)

func helperPreparation() (judgeworkspace.Preparation, *casefiletest.Baselines) {
	baselines := casefiletest.NewBaselines()
	return judgeworkspace.Preparation{Baselines: baselines, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, baselines
}

type scriptedServer struct {
	sendtoserver.Server
	remote  *preparebaseline.RemoteBaseline
	err     error
	fetched []string
}

func (s *scriptedServer) PublishedGate(context.Context, string) (sendtoserver.Gate, error) {
	return sendtoserver.Gate{}, nil
}

func (s *scriptedServer) DeclareGavelspace(context.Context, string, []string) error { return nil }

func (s *scriptedServer) DefaultBranch(context.Context, string) (string, error) {
	return "", preparebaseline.ErrRemoteProjectNotFound
}

func (s *scriptedServer) FetchBaseline(_ context.Context, projectKey string) (*preparebaseline.RemoteBaseline, error) {
	s.fetched = append(s.fetched, projectKey)
	return s.remote, s.err
}

func serverWithBaseline() *scriptedServer {
	return &scriptedServer{remote: &preparebaseline.RemoteBaseline{HasPrevious: true, Fingerprints: map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp1", "fp2"}}}}
}

func seededLocalBaseline(t *testing.T) (judgeworkspace.Preparation, *casefiletest.Baselines) {
	t.Helper()
	preparation, baselines := helperPreparation()
	tenantID, err := tenant.ParseTenantID(localTenantID)
	require.NoError(t, err)
	projectID, err := projectvo.ParseProjectID(coreProjectID)
	require.NoError(t, err)
	casefiletest.SeedBaseline(t, baselines, tenantID, projectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	return preparation, baselines
}

func coreProjects() []declaredworkspace.Project {
	return []declaredworkspace.Project{{ID: coreProjectID, Key: "core", Name: "core", DefaultBranch: "main"}}
}

func TestPrepareBaselines_EmptyProjectsReturnsEmpty(t *testing.T) {
	preparation, _ := helperPreparation()

	result, err := preparation.PrepareBaselines(context.Background(), localTenantID, nil, "", false)
	require.NoError(t, err)

	assert.Empty(t, result.Baselines)
}

func TestPrepareBaselines_ReturnsBaselines(t *testing.T) {
	preparation, _ := helperPreparation()
	projects := []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333333", Key: "core", Name: "core", DefaultBranch: "main"},
	}

	result, err := preparation.PrepareBaselines(context.Background(), localTenantID, projects, "", false)
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "core", result.Baselines[0].ProjectName)
	assert.False(t, result.Baselines[0].HasPrevious)
}

func TestPrepareBaselines_AsksTheServerForTheKeyOfTheProject(t *testing.T) {
	server := serverWithBaseline()
	preparation, _ := helperPreparation()
	preparation.Server = server
	projects := []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333333", Key: "my-service", Name: "My Service", DefaultBranch: "main"},
	}

	result, err := preparation.PrepareBaselines(context.Background(), localTenantID, projects, "", false)
	require.NoError(t, err)

	assert.Equal(t, []string{"my-service"}, server.fetched)
	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "My Service", result.Baselines[0].ProjectName)
}

func TestPrepareBaselines_WithServer(t *testing.T) {
	server := serverWithBaseline()
	preparation, _ := helperPreparation()
	preparation.Server = server
	projects := []declaredworkspace.Project{
		{ID: "33333333-3333-3333-3333-333333333333", Key: "core", Name: "core", DefaultBranch: "main"},
	}

	result, err := preparation.PrepareBaselines(context.Background(), localTenantID, projects, "", false)
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, []string{"core"}, server.fetched)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "server", result.Baselines[0].Source)
}

func TestPrepareBaselines_ALocalRunWithAServerNeverComparesAgainstTheLocalBaselineWhenTheServerHasNone(t *testing.T) {
	preparation, _ := seededLocalBaseline(t)
	preparation.Server = &scriptedServer{err: fmt.Errorf("status 404: %w", preparebaseline.ErrRemoteBaselineNotFound)}

	result, err := preparation.PrepareBaselines(context.Background(), localTenantID, coreProjects(), "https://gavel.example.com", false)

	require.NoError(t, err)
	require.Len(t, result.Baselines, 1)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.Empty(t, result.Baselines[0].Source)
}

func TestPrepareBaselines_ALocalRunWithAServerFailsNamingServerAndProjectWhenTheBaselineCannotBeRead(t *testing.T) {
	preparation, _ := seededLocalBaseline(t)
	cause := errors.New("status 503")
	preparation.Server = &scriptedServer{err: cause}

	_, err := preparation.PrepareBaselines(context.Background(), localTenantID, coreProjects(), "https://gavel.example.com", false)

	require.ErrorIs(t, err, cause)
	var unreadable judgeworkspace.BaselineOnServerUnreadableError
	require.ErrorAs(t, err, &unreadable)
	assert.Equal(t, "https://gavel.example.com", unreadable.Server)
	assert.Contains(t, err.Error(), "core")
}

func TestPrepareBaselines_ARunThatWillBeSentFailsWhenTheBaselineOfTheServerCannotBeRead(t *testing.T) {
	preparation, _ := seededLocalBaseline(t)
	cause := errors.New("status 503")
	preparation.Server = &scriptedServer{err: cause}

	_, err := preparation.PrepareBaselines(context.Background(), localTenantID, coreProjects(), "https://gavel.example.com", false)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "https://gavel.example.com")
}

func TestPrepareBaselines_WithoutAServerAnUnreadableLocalBaselineStopsTheRun(t *testing.T) {
	preparation, baselines := helperPreparation()
	baselines.FindErr = fmt.Errorf(".gavel/baseline/core/findings: %w", baseline.ErrBaselineUnreadable)

	_, err := preparation.PrepareBaselines(context.Background(), localTenantID, coreProjects(), "", false)

	require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
	assert.Contains(t, err.Error(), "core")
}

func TestPrepareBaselines_WithoutAServerTheLocalBaselineStillCounts(t *testing.T) {
	preparation, _ := seededLocalBaseline(t)

	result, err := preparation.PrepareBaselines(context.Background(), localTenantID, coreProjects(), "", false)

	require.NoError(t, err)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "local", result.Baselines[0].Source)
}

func TestMarkWhereTheGateCameFrom(t *testing.T) {
	gated := []finalize.RulingView{{Subtype: "code_quality", Passed: true, State: "passed"}, {Subtype: "tool_execution", Passed: true, State: "passed"}}
	results := []judgeworkspace.ProjectResult{
		{Name: "served", JudgedBy: judgeworkspace.JudgedByServer, Rulings: gated},
		{Name: "adopted", JudgedBy: judgeworkspace.JudgedByServer, GateAdopted: true, Rulings: gated},
		{Name: "draft", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: gated},
		{Name: "plain", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: gated},
	}
	declared := map[string]int{"adopted": 1, "plain": 1}

	judgeworkspace.MarkWhereTheGateCameFrom(results, judgeworkspace.GateSources{"draft": {From: "server", Rules: 2}}, declared, "https://gavel.example.com")

	assert.Equal(t, "server", results[0].GateFrom, "the server judged it with the gate it has")
	assert.Empty(t, results[0].ServerURL)
	assert.Equal(t, "gavel.yaml", results[1].GateFrom, "the run that set the gate of the server brought it from gavel.yaml")
	assert.Equal(t, "server", results[2].GateFrom, "a local run with the gate the server publishes")
	assert.Equal(t, "https://gavel.example.com", results[2].ServerURL)
	assert.Equal(t, "gavel.yaml", results[3].GateFrom)
	assert.Empty(t, results[3].ServerURL)
}

func TestMarkWhereTheGateCameFrom_NoneIsReadFromTheGateNotFromTheRulingsOfTheRun(t *testing.T) {
	lintRulings := []finalize.RulingView{{Subtype: "tool_execution", Passed: true, State: "passed"}}
	judgeRulings := []finalize.RulingView{{Subtype: "tool_execution", Passed: true, State: "passed"}, {Subtype: "tests", Passed: true, State: "passed"}}
	results := []judgeworkspace.ProjectResult{
		{Name: "only-coverage-lint", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: lintRulings},
		{Name: "no-gate-lint", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: lintRulings},
		{Name: "no-gate-judge", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: judgeRulings},
		{Name: "emptied-on-server", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: judgeRulings},
		{Name: "only-on-server", JudgedBy: judgeworkspace.JudgedByLocal, Rulings: lintRulings},
		{Name: "judged-by-server-without-gate", JudgedBy: judgeworkspace.JudgedByServer, Rulings: judgeRulings},
	}
	declared := map[string]int{"only-coverage-lint": 1, "emptied-on-server": 3}
	drafts := judgeworkspace.GateSources{"emptied-on-server": {From: "server", Rules: 0}, "only-on-server": {From: "server", Rules: 2}}

	judgeworkspace.MarkWhereTheGateCameFrom(results, drafts, declared, "https://gavel.example.com")

	want := map[string]string{
		"only-coverage-lint":            "gavel.yaml",
		"no-gate-lint":                  "none",
		"no-gate-judge":                 "none",
		"emptied-on-server":             "none",
		"only-on-server":                "server",
		"judged-by-server-without-gate": "none",
	}
	for _, result := range results {
		assert.Equal(t, want[result.Name], result.GateFrom, result.Name)
		if want[result.Name] == "none" {
			assert.Contains(t, codes(result.Notes()), judgeworkspace.NoteNoQualityGate, result.Name)
			assert.Contains(t, texts(result.Notes()), "No quality gate is set for "+result.Name+": nothing was demanded, so PASS says nothing of its quality, and no new finding is accepted.")
		} else {
			assert.NotContains(t, codes(result.Notes()), judgeworkspace.NoteNoQualityGate, result.Name)
		}
	}
}

func TestMarkWhereTheGateCameFrom_AProjectThatWasNotJudgedHasNoGate(t *testing.T) {
	results := []judgeworkspace.ProjectResult{{Name: "ghost", Verdict: "fail", NotJudged: "no target"}}

	judgeworkspace.MarkWhereTheGateCameFrom(results, judgeworkspace.GateSources{"ghost": {From: "server", Rules: 2}}, map[string]int{"ghost": 1}, "https://gavel.example.com")

	assert.Empty(t, results[0].GateFrom)
	assert.Empty(t, results[0].ServerURL)
}
