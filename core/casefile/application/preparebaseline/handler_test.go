package preparebaseline_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
)

func command(t *testing.T, name string) preparebaseline.Command {
	t.Helper()
	return mustCommand(t, []preparebaseline.ProjectInput{{ID: testProjectID.String(), Name: name, DefaultBranch: "main"}}, testTenant.String())
}

func TestExecuteFetchesBaselineFromServer(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core|main": {Fingerprints: []string{"fp-1", "fp-2"}, ArchViolationIDs: []string{"arch-1"}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "core", result.Baselines[0].ProjectName)
	assert.Equal(t, 2, result.Baselines[0].FingerprintCount)
	assert.Equal(t, []string{"arch-1"}, result.Baselines[0].ArchIDs)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "server", result.Baselines[0].Source)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-1", "fp-2"}, stored.Standing().Fingerprints())
	assert.Equal(t, []string{"arch-1"}, stored.Standing().ViolationIDs())
}

func TestExecuteAdoptingTheServerBaselineReplacesTheLocalOne(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core|main": {Fingerprints: []string{"fp-server"}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-server"}, stored.Standing().Fingerprints())
	assert.Equal(t, 2, int(stored.Version()))
}

func TestExecuteUsesLocalBaselineWhenNoFetcher(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, []string{"arch-1"}))

	handler := preparebaseline.NewHandler(baselines)

	result, err := handler.Execute(context.Background(), command(t, "local"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, 1, result.Baselines[0].FingerprintCount)
	assert.Equal(t, []string{"arch-1"}, result.Baselines[0].ArchIDs)
	assert.True(t, result.Baselines[0].HasPrevious)
	assert.Equal(t, "local", result.Baselines[0].Source)
}

func TestExecuteFallsBackToLocalWhenTheServerHasNoBaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	casefiletest.SeedBaseline(t, baselines, testTenant, testProjectID, "main", casefiletest.Standing([]string{"fp-local"}, nil))
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{}}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, "local", result.Baselines[0].Source)
}

func TestExecuteNoBaselineFirstRun(t *testing.T) {
	baselines := casefiletest.NewBaselines()

	handler := preparebaseline.NewHandler(baselines)

	result, err := handler.Execute(context.Background(), command(t, "new"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.Zero(t, result.Baselines[0].FingerprintCount)
	assert.Equal(t, 0, baselines.SaveAttempts["main"])
}

func TestExecuteRemoteBaselineSaveErrorLogsWarning(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.SaveErr = errors.New("disk full")
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core|main": {Fingerprints: []string{"fp-1"}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "server", result.Baselines[0].Source)
}

func TestExecuteRemoteBaselineSkipsInvalidFingerprints(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		baselines: map[string]*preparebaseline.RemoteBaseline{
			"core|main": {Fingerprints: []string{"valid-fp", "", "  "}, HasPrevious: true},
		},
	}

	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.Equal(t, 1, result.Baselines[0].FingerprintCount)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"valid-fp"}, stored.Standing().Fingerprints())
}

func TestExecuteReportsNoBaselineForAnInvalidProjectID(t *testing.T) {
	handler := preparebaseline.NewHandler(casefiletest.NewBaselines())
	cmd := mustCommand(t, []preparebaseline.ProjectInput{{ID: "not-a-uuid", Name: "core", DefaultBranch: "main"}}, testTenant.String())

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	require.Len(t, result.Baselines, 1)
	assert.Equal(t, "core", result.Baselines[0].ProjectName)
	assert.False(t, result.Baselines[0].HasPrevious)
}

func TestExecuteReportsNoBaselineForAnInvalidDefaultBranch(t *testing.T) {
	handler := preparebaseline.NewHandler(casefiletest.NewBaselines())
	cmd := mustCommand(t, []preparebaseline.ProjectInput{{ID: testProjectID.String(), Name: "core", DefaultBranch: ""}}, testTenant.String())

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.False(t, result.Baselines[0].HasPrevious)
}

func TestExecuteReportsNoBaselineWhenTheStoredOneCannotBeRead(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	baselines.FindErr = errors.New("db down")
	handler := preparebaseline.NewHandler(baselines)

	result, err := handler.Execute(context.Background(), command(t, "core"))
	require.NoError(t, err)

	assert.False(t, result.Baselines[0].HasPrevious)
}

func TestExecuteRejectsAnInvalidTenant(t *testing.T) {
	handler := preparebaseline.NewHandler(casefiletest.NewBaselines())
	cmd := mustCommand(t, []preparebaseline.ProjectInput{{ID: testProjectID.String(), Name: "core", DefaultBranch: "main"}}, "not-a-uuid")

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tenant id")
}

func TestNewHandlerPanicsOnNilRepository(t *testing.T) {
	assert.Panics(t, func() { preparebaseline.NewHandler(nil) })
}

func TestNewCommandRejectsEmptyProjectName(t *testing.T) {
	_, err := preparebaseline.NewCommand(testTenant.String(), []preparebaseline.ProjectInput{{Name: "", DefaultBranch: "main"}})
	assert.ErrorIs(t, err, preparebaseline.ErrInvalidCommand)
}

func mustCommand(t *testing.T, projects []preparebaseline.ProjectInput, tenantID string) preparebaseline.Command {
	t.Helper()
	cmd, err := preparebaseline.NewCommand(tenantID, projects)
	require.NoError(t, err)
	return cmd
}
