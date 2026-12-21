package aggregates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestProject_Baseline_DefaultEmpty(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	assert.NoError(t, err)

	baseline := project.Baseline("main")
	assert.False(t, baseline.HasPrevious())
	assert.Empty(t, baseline.Fingerprints())
}

func TestProject_UpdateBaseline(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	assert.NoError(t, err)

	cov := 85.0
	project.UpdateBaseline("main", []string{"fp2", "fp1"}, []string{"arch1"}, &cov, nil)

	baseline := project.Baseline("main")
	assert.True(t, baseline.HasPrevious())
	assert.Equal(t, []string{"fp1", "fp2"}, baseline.Fingerprints())
	assert.Equal(t, []string{"arch1"}, baseline.ArchIDs())
	require.NotNil(t, baseline.CoveragePercent())
	assert.InDelta(t, 85.0, *baseline.CoveragePercent(), 0.001)
}

func TestProject_UpdateBaselineNilCoverage(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	assert.NoError(t, err)

	project.UpdateBaseline("main", []string{"fp1"}, nil, nil, nil)

	baseline := project.Baseline("main")
	assert.Nil(t, baseline.CoveragePercent())
}

func TestProject_UpdateBaseline_MultipleBranches(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	assert.NoError(t, err)

	project.UpdateBaseline("main", []string{"fp1"}, nil, nil, nil)
	project.UpdateBaseline("develop", []string{"fp2"}, nil, nil, nil)

	assert.Equal(t, []string{"fp1"}, project.Baseline("main").Fingerprints())
	assert.Equal(t, []string{"fp2"}, project.Baseline("develop").Fingerprints())
}

func TestProject_UpdateBaseline_Replaces(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	assert.NoError(t, err)

	project.UpdateBaseline("main", []string{"old"}, nil, nil, nil)
	project.UpdateBaseline("main", []string{"new"}, nil, nil, nil)

	assert.Equal(t, []string{"new"}, project.Baseline("main").Fingerprints())
}

func TestProject_RatchetBaseline(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	require.NoError(t, err)

	cov := 80.0
	project.UpdateBaseline("main", []string{"fp1", "fp2", "fp3"}, []string{"a1", "a2"}, &cov, nil)

	project.RatchetBaseline("main", []string{"fp2", "fp3", "fp4"}, []string{"a2", "a3"})

	baseline := project.Baseline("main")
	assert.Equal(t, []string{"fp2", "fp3"}, baseline.Fingerprints())
	assert.Equal(t, []string{"a2"}, baseline.ArchIDs())
	require.NotNil(t, baseline.CoveragePercent())
	assert.InDelta(t, 80.0, *baseline.CoveragePercent(), 0.001)
}

func TestProject_RatchetBaselineNoExistingBaseline(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	require.NoError(t, err)

	project.RatchetBaseline("main", []string{"fp1"}, []string{"a1"})

	baseline := project.Baseline("main")
	assert.False(t, baseline.HasPrevious())
}

func TestProject_SeedBaselineIfAbsent_SeedsWhenNone(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	require.NoError(t, err)

	cov := 57.5
	seeded := project.SeedBaselineIfAbsent("main", []string{"fp1", "fp2"}, []string{"a1"}, &cov, nil)

	assert.True(t, seeded)
	baseline := project.Baseline("main")
	assert.True(t, baseline.HasPrevious())
	assert.Equal(t, []string{"fp1", "fp2"}, baseline.Fingerprints())
	assert.Equal(t, []string{"a1"}, baseline.ArchIDs())
	require.NotNil(t, baseline.CoveragePercent())
	assert.InDelta(t, 57.5, *baseline.CoveragePercent(), 0.001)
}

func TestProject_SeedBaselineIfAbsent_NoOpWhenExists(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	require.NoError(t, err)

	cov := 80.0
	project.UpdateBaseline("main", []string{"existing"}, []string{"a-existing"}, &cov, nil)

	newCov := 90.0
	seeded := project.SeedBaselineIfAbsent("main", []string{"new"}, []string{"a-new"}, &newCov, nil)

	assert.False(t, seeded)
	baseline := project.Baseline("main")
	assert.Equal(t, []string{"existing"}, baseline.Fingerprints())
	assert.Equal(t, []string{"a-existing"}, baseline.ArchIDs())
	require.NotNil(t, baseline.CoveragePercent())
	assert.InDelta(t, 80.0, *baseline.CoveragePercent(), 0.001)
}

func TestProject_Baselines(t *testing.T) {
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	assert.NoError(t, err)

	project.UpdateBaseline("main", []string{"fp1"}, nil, nil, nil)
	project.UpdateBaseline("dev", []string{"fp2"}, nil, nil, nil)

	all := project.Baselines()
	assert.Len(t, all, 2)
	assert.Equal(t, []string{"fp1"}, all["main"].Fingerprints())
	assert.Equal(t, []string{"fp2"}, all["dev"].Fingerprints())
}
