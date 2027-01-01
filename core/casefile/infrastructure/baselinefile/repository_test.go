package baselinefile_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/offer"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fixture struct {
	workspace string
	project   projectvo.ProjectID
	policies  *getpolicy.Handler
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	projects := projectmemory.NewProjectRepository()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//server/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projects.Save(context.Background(), project))
	return fixture{workspace: t.TempDir(), project: project.ID(), policies: getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects))}
}

func (env fixture) repository() *baselinefile.Repository {
	return baselinefile.NewRepository(env.workspace, env.policies)
}

func (env fixture) dir() string {
	return filepath.Join(env.workspace, ".gavel", "baseline", "backend")
}

func (env fixture) write(t *testing.T, name, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(env.dir(), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(env.dir(), name), []byte(content), 0o644))
}

func (env fixture) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(env.dir(), name))
	require.NoError(t, err)
	return string(data)
}

func (env fixture) exists(name string) bool {
	_, err := os.Stat(filepath.Join(env.dir(), name))
	return err == nil
}

func (env fixture) find(t *testing.T, repo *baselinefile.Repository, branch string) (baseline.Baseline, error) {
	t.Helper()
	found, err := repo.FindByBranch(context.Background(), testTenant, env.project, branchOf(t, branch))
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("find baseline: %w", err)
	}
	return found, nil
}

func (env fixture) seed(t *testing.T, repo *baselinefile.Repository, branch string, first standing.Standing) error {
	t.Helper()
	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, branch), first)
	require.NoError(t, err)
	if err := repo.Save(context.Background(), seeded); err != nil {
		return fmt.Errorf("save baseline: %w", err)
	}
	return nil
}

func branchOf(t *testing.T, name string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func measured(t *testing.T, percent float64, files ...standing.FileCoverage) standing.Coverage {
	t.Helper()
	coverage, err := standing.NewCoverage(percent, files)
	require.NoError(t, err)
	return coverage
}

func fileOf(t *testing.T, path string, covered, uncovered []int) standing.FileCoverage {
	t.Helper()
	file, err := standing.NewFileCoverage(path, covered, uncovered)
	require.NoError(t, err)
	return file
}

func plain(fingerprints []string, violations []string) standing.Standing {
	return standing.New(casefiletest.KnownFindings(fingerprints), casefiletest.Violations(violations), standing.Unmeasured())
}

func TestSavingTheDefaultBranchWritesTheFormatOnDisk(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()

	require.NoError(t, env.seed(t, repo, "main", standing.New(casefiletest.KnownFindings([]string{"fp2", "fp1"}), standing.KnownViolations([]string{"arch1"}), measured(t, 57.5))))

	assert.Equal(t, "fp1\nfp2\n", env.read(t, "findings"))
	assert.Equal(t, "arch1\n", env.read(t, "architecture"))
	assert.Equal(t, "57.5\n", env.read(t, "coverage"))
	assert.Equal(t, `{"percent":57.5,"counts_untested_files":true,"excludes_test_code":true,"by_file":[]}`, env.read(t, "coverage.json"))
}

func TestSavingFileCoverageWritesTheJSONFormatOnDisk(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	coverage := measured(t, 75,
		fileOf(t, "pkg/a.go", []int{1, 2, 3}, []int{4, 5}),
		fileOf(t, "pkg/b.go", []int{10}, nil),
	)

	require.NoError(t, env.seed(t, repo, "main", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), coverage)))

	assert.Equal(t, `{"percent":75,"counts_untested_files":true,"excludes_test_code":true,"by_file":[{"file_path":"pkg/a.go","covered":[1,2,3],"uncovered":[4,5]},{"file_path":"pkg/b.go","covered":[10]}]}`, env.read(t, "coverage.json"))
	assert.Equal(t, "75\n", env.read(t, "coverage"))
}

func TestTheDefaultBranchSurvivesANewRepository(t *testing.T) {
	env := newFixture(t)
	coverage := measured(t, 75, fileOf(t, "pkg/a.go", []int{1, 2, 3}, []int{4, 5}), fileOf(t, "pkg/b.go", []int{10}, nil))
	require.NoError(t, env.seed(t, env.repository(), "main", standing.New(casefiletest.KnownFindings([]string{"fp2", "fp1"}), standing.KnownViolations([]string{"arch1"}), coverage)))

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"fp1", "fp2"}, found.Standing().Fingerprints())
	assert.Equal(t, []string{"arch1"}, found.Standing().ViolationIDs())
	percent, ok := found.Standing().Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 75, percent, 0.001)
	files := found.Standing().Coverage().Files()
	require.Len(t, files, 2)
	assert.Equal(t, "pkg/a.go", files[0].Path())
	assert.Equal(t, []int{1, 2, 3}, files[0].Covered())
	assert.Equal(t, []int{4, 5}, files[0].Uncovered())
	assert.Equal(t, "pkg/b.go", files[1].Path())
	assert.Nil(t, files[1].Uncovered())
	assert.Equal(t, "main", found.Branch().String())
	assert.Equal(t, env.project, found.ProjectID())
	assert.Equal(t, testTenant, found.TenantID())
}

func TestACoverageFileAloneIsReadAsUnmeasuredBecauseItDidNotCountTheFilesWithoutTests(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "coverage", "85.5\n")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"fp1"}, found.Standing().Fingerprints())
	assert.False(t, found.Standing().Coverage().IsMeasured())
}

func TestCoverageByFileWithoutTheMarkIsReadAsUnmeasured(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "coverage", "85.5\n")
	env.write(t, "coverage.json", `{"percent":85.5,"by_file":[{"file_path":"a.go","covered":[1],"uncovered":[2]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.False(t, found.Standing().Coverage().IsMeasured())
	assert.Empty(t, found.Standing().Coverage().Files())
}

func TestCoverageByFileWithTheMarkIsMeasured(t *testing.T) {
	env := newFixture(t)
	env.write(t, "coverage.json", `{"percent":85.5,"counts_untested_files":true,"by_file":[{"file_path":"a.go","covered":[1],"uncovered":[2]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	percent, ok := found.Standing().Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 85.5, percent, 0.001)
	assert.Len(t, found.Standing().Coverage().Files(), 1)
}

func TestAFalseMarkIsNoMark(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "coverage.json", `{"percent":85.5,"counts_untested_files":false,"by_file":[]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.False(t, found.Standing().Coverage().IsMeasured())
}

func TestACoverageWithRustFilesSavedBeforeTestCodeWasLeftOutIsReadAsNotMeasured(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "coverage.json", `{"percent":93.2,"counts_untested_files":true,"by_file":[{"file_path":"cov/src/lib.rs","covered":[1],"uncovered":[2]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.False(t, found.Standing().Coverage().IsMeasured())
}

func TestACoverageWithRustFilesThatLeavesTestCodeOutIsRead(t *testing.T) {
	env := newFixture(t)
	env.write(t, "coverage.json", `{"percent":50,"counts_untested_files":true,"excludes_test_code":true,"by_file":[{"file_path":"cov/src/lib.rs","covered":[1],"uncovered":[2]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	percent, measured := found.Standing().Coverage().Percent()
	assert.True(t, measured)
	assert.InDelta(t, 50, percent, 0.001)
}

func TestACoverageWithoutRustFilesSavedBeforeTestCodeWasLeftOutIsStillRead(t *testing.T) {
	env := newFixture(t)
	env.write(t, "coverage.json", `{"percent":80,"counts_untested_files":true,"by_file":[{"file_path":"a.go","covered":[1],"uncovered":[2]},{"file_path":"web/a.ts","covered":[1]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.True(t, found.Standing().Coverage().IsMeasured())
}

func TestAFalseMarkForTestCodeIsNoMark(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "coverage.json", `{"percent":80,"counts_untested_files":true,"excludes_test_code":false,"by_file":[{"file_path":"a.rs","covered":[1]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.False(t, found.Standing().Coverage().IsMeasured())
}

func TestAMeasuredCoverageWithoutFilesSurvivesANewRepository(t *testing.T) {
	env := newFixture(t)
	require.NoError(t, env.seed(t, env.repository(), "main", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), measured(t, 57.5))))

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	percent, ok := found.Standing().Coverage().Percent()
	assert.True(t, ok)
	assert.InDelta(t, 57.5, percent, 0.001)
}

func TestAMissingArchitectureFileMeansTheViolationsAreUnknown(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.False(t, found.Standing().Violations().IsKnown())
	assert.Empty(t, found.Standing().ViolationIDs())
}

func TestAFailingRunDoesNotSeedANewViolationIntoABaselineWithAnEmptyArchitectureFile(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "architecture", "")
	repo := env.repository()
	stored, err := env.find(t, repo, "main")
	require.NoError(t, err)
	failed, err := verdict.ReconstituteResult("fail", nil, time.Now())
	require.NoError(t, err)

	stored.ApplyVerdict(offer.Of(failed, standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.KnownViolations([]string{"rule:a:b"}), standing.Unmeasured()), time.Time{}))
	require.NoError(t, repo.Save(context.Background(), stored))

	assert.Equal(t, "", env.read(t, "architecture"))
	next, err := env.find(t, env.repository(), "main")
	require.NoError(t, err)
	assert.True(t, next.Standing().Violations().IsKnown())
	assert.NotContains(t, next.Standing().ViolationIDs(), "rule:a:b")
}

func TestMissingFilesMeanNotFound(t *testing.T) {
	env := newFixture(t)

	_, err := env.find(t, env.repository(), "main")

	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestAnEmptyFindingsFileIsAKnownBaselineWithoutFindings(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "  \n")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Empty(t, found.Standing().Fingerprints())
}

func TestAnEmptyArchitectureFileIsAKnownBaselineWithoutViolations(t *testing.T) {
	env := newFixture(t)
	env.write(t, "architecture", "")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.True(t, found.Standing().Violations().IsKnown())
	assert.Empty(t, found.Standing().ViolationIDs())
}

func TestACleanBaselineIsWrittenAsEmptyFilesAndReadBackAsKnown(t *testing.T) {
	env := newFixture(t)
	require.NoError(t, env.seed(t, env.repository(), "main", standing.New(casefiletest.KnownFindings(nil), standing.KnownViolations(nil), standing.Unmeasured())))

	assert.Equal(t, "", env.read(t, "findings"))
	assert.Equal(t, "", env.read(t, "architecture"))
	found, err := env.find(t, env.repository(), "main")
	require.NoError(t, err)
	assert.True(t, found.Standing().Violations().IsKnown())
	assert.Empty(t, found.Standing().Fingerprints())
}

func TestUnknownViolationsAreNotWrittenAsAnArchitectureFile(t *testing.T) {
	env := newFixture(t)
	require.NoError(t, env.seed(t, env.repository(), "main", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), standing.Unmeasured())))

	assert.False(t, env.exists("architecture"))
}

func TestBaselineFileContract(t *testing.T) {
	casefiletest.VerifyBaselineRepositoryContract(t, func(t *testing.T) casefiletest.BaselineSubject {
		t.Helper()
		env := newFixture(t)
		return casefiletest.BaselineSubject{Repository: env.repository(), TenantID: testTenant, ProjectID: env.project, Branch: "main"}
	})
}

func TestAPlainCoverageFileThatDoesNotParseIsNotRead(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "non numeric", content: "abc\n"},
		{name: "out of range", content: "250\n"},
		{name: "not a number", content: "NaN\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newFixture(t)
			env.write(t, "findings", "fp1\n")
			env.write(t, "coverage", testCase.content)

			found, err := env.find(t, env.repository(), "main")

			require.NoError(t, err)
			assert.Equal(t, []string{"fp1"}, found.Standing().Fingerprints())
			assert.False(t, found.Standing().Coverage().IsMeasured())
		})
	}
}

func TestAnUnreadableBaselineFileStopsTheRead(t *testing.T) {
	tests := []struct {
		name string
		file string
		body string
	}{
		{name: "corrupted json", file: "coverage.json", body: "{invalid json"},
		{name: "out of range percent", file: "coverage.json", body: `{"percent":-3,"counts_untested_files":true,"by_file":[]}`},
		{name: "blank file path", file: "coverage.json", body: `{"percent":80,"counts_untested_files":true,"by_file":[{"file_path":"","covered":[1]}]}`},
		{name: "truncated json without the mark", file: "coverage.json", body: `{"percent":`},
		{name: "marker opening in findings", file: "findings", body: "<<<<<<< HEAD\nfp1\n=======\nfp2\n>>>>>>> branch\n"},
		{name: "marker base in findings", file: "findings", body: "fp1\n||||||| base\n"},
		{name: "marker separator in architecture", file: "architecture", body: "rule:a:b\n=======\nrule:c:d\n"},
		{name: "marker closing in architecture", file: "architecture", body: "rule:a:b\n>>>>>>> branch\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newFixture(t)
			env.write(t, "findings", "fp1\n")
			env.write(t, testCase.file, testCase.body)

			_, err := env.find(t, env.repository(), "main")

			require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
			assert.Contains(t, err.Error(), ".gavel/baseline/backend/"+testCase.file)
			assert.Contains(t, err.Error(), "restore it from git")
			assert.NotContains(t, err.Error(), "load baseline files")
			assert.NotContains(t, err.Error(), "read baseline files")
		})
	}
}

func TestAnUnreadableCoverageAloneStopsTheRead(t *testing.T) {
	env := newFixture(t)
	env.write(t, "coverage.json", "{invalid json")

	_, err := env.find(t, env.repository(), "main")

	require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
}

func TestACoverageFileThatCannotBeReadStopsTheRead(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	require.NoError(t, os.Mkdir(filepath.Join(env.dir(), "coverage.json"), 0o755))

	_, err := env.find(t, env.repository(), "main")

	require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
}

func TestWithoutTheMarkTheRestOfTheCoverageIsNotValidated(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\n")
	env.write(t, "coverage.json", `{"percent":-3,"by_file":[{"file_path":"","covered":[0]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"fp1"}, found.Standing().Fingerprints())
	assert.False(t, found.Standing().Coverage().IsMeasured())
}

func TestAMarkerSymbolInsideALineIsNotAMarker(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "a=======b\n<<<<<<<x\n")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"<<<<<<<x", "a=======b"}, found.Standing().Fingerprints())
}

func TestStagingOverAnUnreadableFileDoesNotReadIt(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "<<<<<<< HEAD\nfp1\n")
	env.write(t, "coverage.json", "{invalid json")
	repo := env.repository()
	staged, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp-server"}, nil))
	require.NoError(t, err)

	require.NoError(t, env.stage(t, repo, staged))

	found, err := env.find(t, repo, "main")
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-server"}, found.Standing().Fingerprints())
	assert.Equal(t, "<<<<<<< HEAD\nfp1\n", env.read(t, "findings"))
	assert.Equal(t, "{invalid json", env.read(t, "coverage.json"))
}

func TestSavingClearsWhatTheNewStandingNoLongerHas(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.KnownViolations([]string{"v1"}), measured(t, 50, fileOf(t, "a.go", []int{1}, nil)))))
	loaded, err := env.find(t, repo, "main")
	require.NoError(t, err)

	cleared, err := baseline.Reconstitute(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp1"}, nil), time.Time{}, loaded.Version())
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), cleared))

	assert.True(t, env.exists("findings"))
	assert.False(t, env.exists("architecture"))
	assert.False(t, env.exists("coverage"))
	assert.False(t, env.exists("coverage.json"))
}

func (env fixture) stage(t *testing.T, repo *baselinefile.Repository, staged baseline.Baseline) error {
	t.Helper()
	if err := repo.Stage(context.Background(), staged); err != nil {
		return fmt.Errorf("stage baseline: %w", err)
	}
	return nil
}

func TestStagingOnTheDefaultBranchLeavesTheFilesUntouched(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", standing.New(casefiletest.KnownFindings([]string{"fp-local"}), standing.KnownViolations([]string{"arch-local"}), measured(t, 50))))
	before := map[string]string{"findings": env.read(t, "findings"), "architecture": env.read(t, "architecture"), "coverage": env.read(t, "coverage")}

	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), standing.New(casefiletest.KnownFindings([]string{"fp-server"}), standing.UnknownViolations(), standing.Unmeasured()))
	require.NoError(t, err)
	require.NoError(t, env.stage(t, repo, seeded))

	for name, content := range before {
		assert.Equal(t, content, env.read(t, name), name)
	}
}

func TestStagingWhenThereAreNoFilesCreatesNone(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp-server"}, nil))
	require.NoError(t, err)

	require.NoError(t, env.stage(t, repo, seeded))

	_, statErr := os.Stat(env.dir())
	assert.True(t, os.IsNotExist(statErr))
}

func TestAStagedBaselineIsWhatTheRunFinds(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp-server"}, nil))
	require.NoError(t, err)
	require.NoError(t, env.stage(t, repo, seeded))

	found, err := env.find(t, repo, "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"fp-server"}, found.Standing().Fingerprints())
}

func TestStagingTwiceInARowKeepsTheLastAndTouchesNoFile(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	for _, fingerprint := range []string{"first", "second"} {
		seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{fingerprint}, nil))
		require.NoError(t, err)
		require.NoError(t, env.stage(t, repo, seeded))
	}

	found, err := env.find(t, repo, "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"second"}, found.Standing().Fingerprints())
	assert.False(t, env.exists("findings"))
}

func TestStagingOverALoadedBaselineReplacesItWhateverItsVersion(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"fp-local"}, []string{"arch-local"})))
	loaded, err := env.find(t, repo, "main")
	require.NoError(t, err)
	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp-server"}, nil))
	require.NoError(t, err)

	require.NoError(t, env.stage(t, repo, seeded))

	found, err := env.find(t, repo, "main")
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-server"}, found.Standing().Fingerprints())
	assert.False(t, found.Standing().Violations().IsKnown())
	assert.Equal(t, "fp-local\n", env.read(t, "findings"))
	err = repo.Save(context.Background(), loaded)
	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
}

func TestAStagedBaselineCanBeSavedByACopyLoadedAfterwardsAndStaysInTheProcess(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp-server"}, nil))
	require.NoError(t, err)
	require.NoError(t, env.stage(t, repo, seeded))
	current, err := env.find(t, repo, "main")
	require.NoError(t, err)
	current.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain([]string{"fp-run"}, nil), time.Time{}))

	require.NoError(t, repo.Save(context.Background(), current))

	found, err := env.find(t, repo, "main")
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-run"}, found.Standing().Fingerprints())
	assert.False(t, env.exists("findings"))
}

func TestSavingAStagedBaselineTouchesNoFile(t *testing.T) {
	env := newFixture(t)
	own := standing.New(casefiletest.KnownFindings([]string{"fp-local"}), standing.KnownViolations([]string{"arch-local"}), measured(t, 50, fileOf(t, "a.go", []int{1}, nil)))
	require.NoError(t, env.seed(t, env.repository(), "main", own))
	before := map[string]string{}
	for _, name := range []string{"findings", "architecture", "coverage", "coverage.json"} {
		before[name] = env.read(t, name)
	}
	repo := env.repository()
	seeded, err := baseline.Seed(testTenant, env.project, branchOf(t, "main"), plain([]string{"fp-server"}, nil))
	require.NoError(t, err)
	require.NoError(t, env.stage(t, repo, seeded))
	current, err := env.find(t, repo, "main")
	require.NoError(t, err)
	current.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain([]string{"fp-run"}, nil), time.Time{}))

	require.NoError(t, repo.Save(context.Background(), current))

	for name, content := range before {
		assert.Equal(t, content, env.read(t, name), name)
	}
}

func TestSavingNoFingerprintsWritesAnEmptyFindingsFile(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"fp1"}, []string{"v1"})))
	loaded, err := env.find(t, repo, "main")
	require.NoError(t, err)

	loaded.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain(nil, []string{"v1"}), time.Time{}))
	require.NoError(t, repo.Save(context.Background(), loaded))

	assert.Equal(t, "", env.read(t, "findings"))
	assert.Equal(t, "v1\n", env.read(t, "architecture"))
}

func TestOtherBranchesLiveInMemoryAndNeverTouchTheFiles(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()

	require.NoError(t, env.seed(t, repo, "feature", plain([]string{"on-feature"}, nil)))

	found, err := env.find(t, repo, "feature")
	require.NoError(t, err)
	assert.Equal(t, []string{"on-feature"}, found.Standing().Fingerprints())
	_, statErr := os.Stat(env.dir())
	assert.True(t, os.IsNotExist(statErr), "saving another branch must not create the baseline directory")

	_, err = env.find(t, env.repository(), "feature")
	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestOtherBranchesDoNotOverwriteTheDefaultBranchFiles(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"on-main"}, nil)))

	require.NoError(t, env.seed(t, repo, "feature", plain([]string{"on-feature"}, nil)))

	assert.Equal(t, "on-main\n", env.read(t, "findings"))
}

func TestAFailedWriteReturnsAnErrorButTheRunKeepsTheBaseline(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, os.MkdirAll(env.dir(), 0o755))
	require.NoError(t, os.Chmod(env.dir(), 0o555))
	t.Cleanup(func() { require.NoError(t, os.Chmod(env.dir(), 0o755)) })

	err := env.seed(t, repo, "main", plain([]string{"fp1"}, nil))

	require.Error(t, err)
	require.NotErrorIs(t, err, baseline.ErrConcurrentUpdate)
	found, findErr := env.find(t, repo, "main")
	require.NoError(t, findErr)
	assert.Equal(t, []string{"fp1"}, found.Standing().Fingerprints())
	assert.Equal(t, 1, found.Version())
}

func TestAFailedDirectoryCreationReturnsAnError(t *testing.T) {
	env := newFixture(t)
	require.NoError(t, os.Chmod(env.workspace, 0o555))
	t.Cleanup(func() { require.NoError(t, os.Chmod(env.workspace, 0o755)) })

	err := env.seed(t, env.repository(), "main", plain([]string{"fp1"}, nil))

	require.Error(t, err)
}

func TestSeedingTheDefaultBranchOverExistingFilesConflicts(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "on-disk\n")

	err := env.seed(t, env.repository(), "main", plain([]string{"fresh"}, nil))

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.Equal(t, "on-disk\n", env.read(t, "findings"))
}

func TestAStaleCopyCannotOverwriteTheDefaultBranch(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"fp1"}, nil)))
	first, err := env.find(t, repo, "main")
	require.NoError(t, err)
	second, err := env.find(t, repo, "main")
	require.NoError(t, err)

	first.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain([]string{"from-first"}, nil), time.Time{}))
	second.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain([]string{"from-second"}, nil), time.Time{}))
	require.NoError(t, repo.Save(context.Background(), first))
	err = repo.Save(context.Background(), second)

	require.ErrorIs(t, err, baseline.ErrConcurrentUpdate)
	assert.Equal(t, "from-first\n", env.read(t, "findings"))
}

func TestAnUnknownProjectIsAnError(t *testing.T) {
	env := newFixture(t)
	unknown := projectvo.NewProjectID(uuid.New())

	_, err := env.repository().FindByBranch(context.Background(), testTenant, unknown, branchOf(t, "main"))

	require.Error(t, err)
	assert.NotErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestSavingForAnUnknownProjectIsAnError(t *testing.T) {
	env := newFixture(t)
	seeded, err := baseline.Seed(testTenant, projectvo.NewProjectID(uuid.New()), branchOf(t, "main"), plain([]string{"fp"}, nil))
	require.NoError(t, err)

	err = env.repository().Save(context.Background(), seeded)

	require.Error(t, err)
}

func TestTheDefaultBranchComesFromTheProjectPolicy(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"on-main"}, nil)))

	_, err := env.find(t, repo, "develop")

	require.ErrorIs(t, err, baseline.ErrBaselineNotFound)
}

func TestSavingFindingsOfAnotherSubtypeThanCodeQualityIsAnErrorAndWritesNoFile(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	filed := standing.New(casefiletest.FindingsOf(map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}), standing.KnownViolations([]string{"v"}), standing.Unmeasured())

	err := env.seed(t, repo, "main", filed)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "sast")
	assert.False(t, env.exists("findings"))
	assert.False(t, env.exists("architecture"))
}

func TestAFindingsFileIsReadAsCodeQuality(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp2\nfp1\n")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"fp1", "fp2"}}, found.Standing().Findings().BySubtype())
}

func TestTheFilesHoldOneBaselinePerProjectAlsoForAProjectThatChangedItsDefaultBranch(t *testing.T) {
	ctx := context.Background()
	projects := projectmemory.NewProjectRepository()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//server/..."), projecttest.Moment)
	require.NoError(t, err)
	trunk, err := projectvo.NewBranch("trunk")
	require.NoError(t, err)
	_, err = project.FollowDefaultBranch(trunk, projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projects.Save(ctx, project))
	env := fixture{workspace: t.TempDir(), project: project.ID(), policies: getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects))}
	env.write(t, "findings", "fp1\n")
	env.write(t, "architecture", "")

	own, err := env.find(t, env.repository(), "trunk")
	_, former := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, []string{"fp1"}, own.Standing().Fingerprints())
	require.ErrorIs(t, former, baseline.ErrBaselineNotFound)
}

func TestAWriteThatCannotReplaceOneFileLeavesEveryFileAsItWas(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", standing.New(casefiletest.KnownFindings([]string{"old"}), standing.KnownViolations([]string{"old-arch"}), measured(t, 50))))
	require.NoError(t, os.Remove(filepath.Join(env.dir(), "coverage.json")))
	require.NoError(t, os.MkdirAll(filepath.Join(env.dir(), "coverage.json", "inside"), 0o755))
	current, err := env.find(t, repo, "main")
	require.NoError(t, err)
	current.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), standing.New(casefiletest.KnownFindings(nil), standing.KnownViolations(nil), measured(t, 90)), time.Time{}))

	err = repo.Save(context.Background(), current)

	require.Error(t, err)
	assert.Equal(t, "old\n", env.read(t, "findings"))
	assert.Equal(t, "old-arch\n", env.read(t, "architecture"))
	assert.Equal(t, "50\n", env.read(t, "coverage"))
	entries, readErr := os.ReadDir(env.dir())
	require.NoError(t, readErr)
	for _, entry := range entries {
		assert.NotContains(t, entry.Name(), ".tmp", "no staged file is left behind")
	}
}

func TestASaveRemovesWhatARunKilledWhileWritingLeftBehind(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"fp1"}, nil)))
	leftovers := []string{".findings-123456.tmp", ".architecture-98765.tmp", ".coverage.json-5.tmp"}
	for _, name := range leftovers {
		require.NoError(t, os.WriteFile(filepath.Join(env.dir(), name), []byte("half"), 0o600))
	}
	current, err := env.find(t, repo, "main")
	require.NoError(t, err)
	current.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain([]string{"fp2"}, nil), time.Time{}))

	require.NoError(t, repo.Save(context.Background(), current))

	entries, readErr := os.ReadDir(env.dir())
	require.NoError(t, readErr)
	for _, entry := range entries {
		assert.NotContains(t, entry.Name(), ".tmp", "a file staged by a run that was killed is removed")
	}
}

func TestAFindingsFileThatHadFindingsIsNeverEmptiedBeforeTheNewOnesAreWritten(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	require.NoError(t, env.seed(t, repo, "main", plain([]string{"fp1"}, nil)))
	before, err := os.Stat(filepath.Join(env.dir(), "findings"))
	require.NoError(t, err)
	current, err := env.find(t, repo, "main")
	require.NoError(t, err)
	current.ApplyVerdict(offer.Of(casefiletest.PassingVerdict(t), plain(nil, nil), time.Time{}))

	require.NoError(t, repo.Save(context.Background(), current))

	after, err := os.Stat(filepath.Join(env.dir(), "findings"))
	require.NoError(t, err)
	assert.False(t, os.SameFile(before, after), "the file is replaced, not truncated in place")
	assert.Empty(t, env.read(t, "findings"))
}

func TestBaselinesOfNobodyAreTheFoldersNoDeclaredProjectWrites(t *testing.T) {
	workspace := t.TempDir()
	for _, folder := range []string{"core", "team/app", "team/old", "web/sub", "gone"} {
		require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".gavel", "baseline", filepath.FromSlash(folder)), 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".gavel", "baseline", "stray.txt"), []byte("x"), 0o644))

	ofNobody := func(declared ...string) []string {
		names, err := baselinefile.BaselinesOfNobody(workspace, declared)
		require.NoError(t, err)
		return names
	}

	assert.Equal(t, []string{"gone", "team/old", "web/sub"}, ofNobody("core", "team/app", "web"), "a project named team/app writes team/app, and team is only the folder that holds it")
	assert.Equal(t, []string{"core", "gone", "team", "web"}, ofNobody())
	assert.Equal(t, []string{"gone", "team/app", "team/old", "web"}, ofNobody("core", "team"), "the folder of team is team, and what is inside it is of whoever writes it")
}

func TestBaselinesOfNobodyIsEmptyWhenThereIsNoBaselineDirectory(t *testing.T) {
	names, err := baselinefile.BaselinesOfNobody(t.TempDir(), []string{"core"})

	require.NoError(t, err)
	assert.Empty(t, names)
}

func scopeOver(t *testing.T, pattern string, excludes ...string) projectvo.Scope {
	t.Helper()
	parsed, err := projectvo.NewTargetPattern(pattern)
	require.NoError(t, err)
	excluded := make([]projectvo.TargetPattern, 0, len(excludes))
	for _, each := range excludes {
		exclude, err := projectvo.NewTargetPattern(each)
		require.NoError(t, err)
		excluded = append(excluded, exclude)
	}
	scope, err := projectvo.NewScope(parsed, excluded)
	require.NoError(t, err)
	return scope
}

func TestTheScopeTheCoverageWasMeasuredOverSurvivesANewRepository(t *testing.T) {
	env := newFixture(t)
	scoped := measured(t, 57.5).MeasuredOver(scopeOver(t, "//server/...", "//server/gen/..."))
	require.NoError(t, env.seed(t, env.repository(), "main", standing.New(casefiletest.KnownFindings([]string{"fp1"}), standing.UnknownViolations(), scoped)))

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	read, known := found.Standing().Coverage().Scope()
	require.True(t, known)
	assert.Equal(t, "//server/...", read.Pattern().String())
	require.Len(t, read.Excludes(), 1)
	assert.Equal(t, "//server/gen/...", read.Excludes()[0].String())
}

func TestACoverageWrittenBeforeScopesWereKeptIsReadWithoutScope(t *testing.T) {
	env := newFixture(t)
	env.write(t, "coverage.json", `{"percent":85.5,"counts_untested_files":true,"by_file":[{"file_path":"a.go","covered":[1],"uncovered":[2]}]}`)

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	_, known := found.Standing().Coverage().Scope()
	assert.False(t, known)
}
