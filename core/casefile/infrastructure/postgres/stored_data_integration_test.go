package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

func TestStoredCaseFilesAndBaselinesThatCannotBeRebuiltAreAFaultOfTheServer(t *testing.T) {
	ctx := context.Background()
	type stored struct {
		project  projectagg.Project
		caseFile casefileagg.CaseFile
	}
	caseFileByID := func(db *database.DB, s stored) error {
		_, err := casefilepostgres.NewRepository(db).FindByID(ctx, testTenantID, s.caseFile.ID())
		return err
	}
	latestVerdict := func(db *database.DB, s stored) error {
		commit := latestverdicts.ProjectCommit{ProjectID: s.project.ID(), CommitSHA: s.caseFile.CommitSHA().String(), Branch: s.caseFile.Branch()}
		_, err := casefilepostgres.NewLatestVerdictFinder(db).LatestVerdicts(ctx, testTenantID, []latestverdicts.ProjectCommit{commit}, true)
		return err
	}
	baselineOf := func(db *database.DB, s stored) error {
		branch, err := casefilevo.NewBranch("main")
		require.NoError(t, err)
		_, err = casefilepostgres.NewBaselineRepository(db).FindByBranch(ctx, testTenantID, s.project.ID(), branch)
		return err
	}
	const conditionThatIsNotOne = `UPDATE rulings SET conditions = '[{"name":"","operator":"??","measured":1,"limit":1,"unit":"x"}]'`
	cases := []struct {
		breakage  string
		statement string
		read      func(*database.DB, stored) error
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
		{"a ruling with a condition that is not one in the latest verdicts", conditionThatIsNotOne, latestVerdict},
		{"a baseline with an origin without a source", `UPDATE project_baselines SET finding_origins = '{"fp-1":{"source":" ","file":"a.go"}}'`, baselineOf},
	}
	for _, scenario := range cases {
		t.Run(scenario.breakage, func(t *testing.T) {
			db := setupDB(t)
			project := insertTestProject(t, db)
			caseFile := newTestCaseFile(t, project.ID(), "stored-data", "main")
			require.NoError(t, caseFile.AddEvidence(newFindingsEvidence(t), time.Now().UTC()))
			repo := casefilepostgres.NewRepository(db)
			judged, err := judgedCaseFile(t, repo, caseFile, newTestVerdict(t))
			require.NoError(t, err)
			require.NoError(t, repo.Save(ctx, judged))
			seedBaseline(t, casefilepostgres.NewBaselineRepository(db), project, "main", standing.New(casefiletest.KnownFindings([]string{"fp-1"}), standing.KnownViolations(nil), standing.Unmeasured()))
			_, err = db.ExecContext(ctx, scenario.statement)
			require.NoError(t, err)

			err = scenario.read(db, stored{project: project, caseFile: judged})

			require.Error(t, err)
			assert.Equal(t, failure.Internal, failure.Of(err))
		})
	}
}
