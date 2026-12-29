package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

type storedRun struct {
	project  projectagg.Project
	caseFile casefileagg.CaseFile
}

func requireInternal(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func caseFileByID(t *testing.T, testDB *database.DB, stored storedRun) {
	t.Helper()
	_, err := casefilepostgres.NewRepository(testDB).FindByID(context.Background(), testTenantID, stored.caseFile.ID())
	requireInternal(t, err)
}

func latestVerdictOf(t *testing.T, testDB *database.DB, stored storedRun) {
	t.Helper()
	commit := latestverdicts.ProjectCommit{ProjectID: stored.project.ID(), CommitSHA: stored.caseFile.CommitSHA().String(), Branch: stored.caseFile.Branch()}
	_, err := casefilepostgres.NewLatestVerdictFinder(testDB).LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commit}, true)
	requireInternal(t, err)
}

func baselineOfMain(t *testing.T, testDB *database.DB, stored storedRun) {
	t.Helper()
	branch, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	_, err = casefilepostgres.NewBaselineRepository(testDB).FindByBranch(context.Background(), testTenantID, stored.project.ID(), branch)
	requireInternal(t, err)
}

func TestStoredCaseFilesAndBaselinesThatCannotBeRebuiltAreAFaultOfTheServer(t *testing.T) {
	const conditionThatIsNotOne = `UPDATE rulings SET conditions = '[{"name":"","operator":"??","measured":1,"limit":1,"unit":"x"}]'`
	cases := []struct {
		breakage  string
		statement string
		read      func(*testing.T, *database.DB, storedRun)
	}{
		{"evidence without a source", `UPDATE evidences SET source = ''`, caseFileByID},
		{"evidence collected on a date that is not one", `UPDATE evidences SET collected_at = 'not-a-date'`, caseFileByID},
		{"a finding with an unknown severity", `UPDATE findings SET severity = 'invalid_severity'`, caseFileByID},
		{"a finding without a rule", `UPDATE findings SET rule_id = ''`, caseFileByID},
		{"a case file with a commit that is not printable", `UPDATE casefiles SET commit_sha = E'a\nb'`, caseFileByID},
		{"a case file with a branch that is not one", `UPDATE casefiles SET branch = E'fea\nture'`, caseFileByID},
		{"a ruling in an unknown state", `UPDATE rulings SET state = 'maybe'`, caseFileByID},
		{"a scope that is not a pattern", `UPDATE casefiles SET scope_pattern = 'not-a-pattern', scope_excludes = '[]'`, caseFileByID},
		{"a ruling with a condition that is not one", conditionThatIsNotOne, caseFileByID},
		{"a ruling with a condition that is not one in the latest verdicts", conditionThatIsNotOne, latestVerdictOf},
		{"a baseline with an origin without a source", `UPDATE project_baselines SET finding_origins = '{"fp-1":{"source":" ","file":"a.go"}}'`, baselineOfMain},
	}
	for _, scenario := range cases {
		t.Run(scenario.breakage, func(t *testing.T) {
			testDB := setupDB(t)
			project := insertTestProject(t, testDB)
			caseFile := newTestCaseFile(t, project.ID(), "stored-data", "main")
			require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
			repo := casefilepostgres.NewRepository(testDB)
			judged, err := judgedCaseFile(t, repo, caseFile, newTestVerdict(t))
			require.NoError(t, err)
			require.NoError(t, repo.Save(context.Background(), judged))
			seedBaseline(t, casefilepostgres.NewBaselineRepository(testDB), project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.KnownViolations(nil), standing.Unmeasured()))
			_, err = testDB.ExecContext(context.Background(), scenario.statement)
			require.NoError(t, err)

			scenario.read(t, testDB, storedRun{project: project, caseFile: judged})
		})
	}
}

func TestStoredLinesThatTheDomainRefusesAreAFaultOfTheServer(t *testing.T) {
	cases := map[string]string{
		"a covered line below the first":    `UPDATE casefile_file_coverage SET covered_lines = '{0,2}'`,
		"an uncovered line below the first": `UPDATE casefile_file_coverage SET uncovered_lines = '{-3}'`,
	}
	for name, statement := range cases {
		t.Run(name, func(t *testing.T) {
			testDB := setupDB(t)
			project := insertTestProject(t, testDB)
			caseFile := newTestCaseFile(t, project.ID(), "stored-lines", "main")
			require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), caseFile))
			store := casefilepostgres.NewFileCoverageStore(testDB)
			entries := []ingestevidence.CoveredFile{{Path: sourcePath(t, "src/main.go"), Lines: fileLines(t, []int{1}, []int{2})}}
			require.NoError(t, store.Save(context.Background(), caseFile.ID(), entries))
			_, err := testDB.ExecContext(context.Background(), statement)
			require.NoError(t, err)

			requireInternal(t, store.Save(context.Background(), caseFile.ID(), entries))
		})
	}
}

func TestStoredLinesThatCannotBeReadBackAreAFaultOfTheServerWhenTheSourceIsAsked(t *testing.T) {
	cases := map[string]string{
		"a covered line that is missing":    `UPDATE casefile_file_coverage SET covered_lines = '{1,NULL}'`,
		"an uncovered line that is missing": `UPDATE casefile_file_coverage SET uncovered_lines = '{NULL}'`,
	}
	for name, statement := range cases {
		t.Run(name, func(t *testing.T) {
			testDB := setupDB(t)
			project := insertTestProject(t, testDB)
			caseFile := newTestCaseFile(t, project.ID(), "stored-source-lines", "main")
			require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), caseFile))
			path := sourcePath(t, "src/main.go")
			require.NoError(t, casefilepostgres.NewFileCoverageStore(testDB).Save(context.Background(), caseFile.ID(),
				[]ingestevidence.CoveredFile{{Path: path, Lines: fileLines(t, []int{1}, []int{2})}}))
			sources := casefilepostgres.NewSourceStore(testDB)
			require.NoError(t, sources.Save(context.Background(), testTenantID, caseFile.ID(), sourceFiles(t, map[string]string{"src/main.go": "package main\n"})))
			_, err := testDB.ExecContext(context.Background(), statement)
			require.NoError(t, err)

			_, err = sources.Find(context.Background(), testTenantID, caseFile.ID(), path)

			requireInternal(t, err)
			var unreadable database.UnreadableError
			assert.ErrorAs(t, err, &unreadable)
		})
	}
}

func TestAnEvidenceWhoseContentIsMissingIsARowThatCannotBeRead(t *testing.T) {
	cases := map[string]struct {
		evidence  func(*testing.T) casefileagg.Evidence
		statement string
	}{
		"coverage":          {newCoverageEvidence, `DELETE FROM coverage_data`},
		"new code coverage": {newNewCodeCoverageEvidence, `DELETE FROM new_code_coverage_data`},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			testDB := setupDB(t)
			project := insertTestProject(t, testDB)
			caseFile := newTestCaseFile(t, project.ID(), "content-missing", "main")
			require.NoError(t, caseFile.AddEvidence(scenario.evidence(t), time.Now().UTC()))
			require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), caseFile))
			_, err := testDB.ExecContext(context.Background(), scenario.statement)
			require.NoError(t, err)

			caseFileByID(t, testDB, storedRun{project: project, caseFile: caseFile})
		})
	}
}
