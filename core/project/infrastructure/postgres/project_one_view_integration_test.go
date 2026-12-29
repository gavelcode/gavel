package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatelanguages"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type projectReading struct {
	name      string
	languages int
	rules     int
}

func TestAProjectIsReadAsItWasAtOneMomentWhileAnotherSaveCommits(t *testing.T) {
	reads := map[string]func(ctx context.Context, repo *projectpostgres.Repository, finder *projectpostgres.ProjectFinder, project projectagg.Project) (projectReading, error){
		"FindByID": func(ctx context.Context, repo *projectpostgres.Repository, _ *projectpostgres.ProjectFinder, project projectagg.Project) (projectReading, error) {
			found, err := repo.FindByID(ctx, testTenantID, project.ID())
			if err != nil {
				return projectReading{}, fmt.Errorf("find project: %w", err)
			}
			return projectReading{name: found.Name().String(), languages: len(found.Languages()), rules: len(found.GatePolicy().Rules())}, nil
		},
		"GetByKey": func(ctx context.Context, _ *projectpostgres.Repository, finder *projectpostgres.ProjectFinder, project projectagg.Project) (projectReading, error) {
			detail, err := finder.GetByKey(ctx, testTenantID, project.Key().String())
			if err != nil {
				return projectReading{}, fmt.Errorf("get project by key: %w", err)
			}
			return projectReading{name: detail.Name, languages: len(detail.Languages), rules: len(detail.QualityGateRules)}, nil
		},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			testDB := setupDB(t)
			repo := projectpostgres.NewRepository(testDB)
			finder := projectpostgres.NewProjectFinder(testDB)
			ctx := context.Background()

			created, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "one-view"), projecttest.Name(t, "Before"), projecttest.TargetPattern(t, "//one/..."), projecttest.Moment)
			require.NoError(t, err)
			require.NoError(t, repo.Save(ctx, created))
			gateCommand, err := updatequalitygate.NewCommand(testTenantID.String(), created.ID().String(), gateinput.Input{
				Rules: []gateinput.RuleInput{{Subtype: "code_quality", Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance}}},
			})
			require.NoError(t, err)
			_, err = updatequalitygate.NewHandler(repo).Execute(ctx, gateCommand)
			require.NoError(t, err)
			languagesCommand, err := updatelanguages.NewCommand(testTenantID.String(), created.ID().String(), []string{"go"})
			require.NoError(t, err)
			_, err = updatelanguages.NewHandler(repo).Execute(ctx, languagesCommand)
			require.NoError(t, err)

			writer, err := testDB.BeginTx(ctx, nil)
			require.NoError(t, err)
			t.Cleanup(func() {
				err := writer.Rollback()
				assert.True(t, err == nil || errors.Is(err, sql.ErrTxDone))
			})
			_, err = writer.ExecContext(ctx, "LOCK TABLE project_languages IN ACCESS EXCLUSIVE MODE")
			require.NoError(t, err)

			type outcome struct {
				reading projectReading
				err     error
			}
			done := make(chan outcome, 1)
			go func() {
				reading, err := read(ctx, repo, finder, created)
				done <- outcome{reading: reading, err: err}
			}()

			require.Eventually(t, func() bool { return readerWaitsForLanguages(ctx, testDB) }, 5*time.Second, 10*time.Millisecond)

			_, err = writer.ExecContext(ctx, "UPDATE projects SET name = 'After', version = version + 1 WHERE id = ?", created.ID().UUID())
			require.NoError(t, err)
			_, err = writer.ExecContext(ctx, "DELETE FROM project_languages WHERE project_id = ?", created.ID().UUID())
			require.NoError(t, err)
			_, err = writer.ExecContext(ctx, "INSERT INTO project_languages (project_id, language) VALUES (?, 'java'), (?, 'python')", created.ID().UUID(), created.ID().UUID())
			require.NoError(t, err)
			_, err = writer.ExecContext(ctx, "DELETE FROM project_quality_gate_rules WHERE project_id = ?", created.ID().UUID())
			require.NoError(t, err)
			require.NoError(t, writer.Commit())

			select {
			case read := <-done:
				require.NoError(t, read.err)
				before := projectReading{name: "Before", languages: 1, rules: 1}
				after := projectReading{name: "After", languages: 2, rules: 0}
				assert.Contains(t, []projectReading{before, after}, read.reading, "the read must be all before or all after the save")
			case <-time.After(10 * time.Second):
				t.Fatal("the read did not finish")
			}
		})
	}
}

func readerWaitsForLanguages(ctx context.Context, testDB *database.DB) bool {
	var waiting int
	err := testDB.QueryRowContext(ctx, `
		SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database()
		  AND wait_event_type = 'Lock'
		  AND query LIKE '%project_languages%'
		  AND query NOT LIKE '%pg_stat_activity%'
	`).Scan(&waiting)
	return err == nil && waiting > 0
}
