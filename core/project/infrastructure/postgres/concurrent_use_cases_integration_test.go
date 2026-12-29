package postgres_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/project/application/gateinput"
	"github.com/usegavel/gavel/core/project/application/updatelanguages"
	"github.com/usegavel/gavel/core/project/application/updatequalitygate"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestConcurrentUseCasesOnTheSameProjectKeepBothChanges(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	changeGate := updatequalitygate.NewHandler(repo)
	changeLanguages := updatelanguages.NewHandler(repo)

	for round := 0; round < 10; round++ {
		created, err := projectagg.NewProject(testTenantID, projecttest.Key(t, fmt.Sprintf("round-%d", round)), projecttest.Name(t, fmt.Sprintf("Round %d", round)), projecttest.TargetPattern(t, "//round/..."), projecttest.Moment)
		require.NoError(t, err)
		require.NoError(t, repo.Save(ctx, created))

		gateCommand, err := updatequalitygate.NewCommand(testTenantID.String(), created.ID().String(), gateinput.Input{
			Rules: []gateinput.RuleInput{{
				Subtype:  "code_quality",
				Strategy: gateinput.StrategyInput{Type: gateinput.StrategyTypeZeroTolerance},
			}},
		})
		require.NoError(t, err)
		languagesCommand, err := updatelanguages.NewCommand(testTenantID.String(), created.ID().String(), []string{"go", "java"})
		require.NoError(t, err)

		start := make(chan struct{})
		var running sync.WaitGroup
		errs := make([]error, 2)
		running.Add(2)
		go func() {
			defer running.Done()
			<-start
			_, errs[0] = changeGate.Execute(ctx, gateCommand)
		}()
		go func() {
			defer running.Done()
			<-start
			_, errs[1] = changeLanguages.Execute(ctx, languagesCommand)
		}()
		close(start)
		running.Wait()

		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		found, err := repo.FindByID(ctx, testTenantID, created.ID())
		require.NoError(t, err)
		assert.Len(t, found.GatePolicy().Rules(), 1, "round %d: the gate change survives", round)
		assert.Len(t, found.Languages(), 2, "round %d: the language change survives", round)
	}
}

func TestUpdateLanguagesStoresARepeatedLanguageOnce(t *testing.T) {
	testDB := setupDB(t)
	repo := projectpostgres.NewRepository(testDB)
	ctx := context.Background()
	handler := updatelanguages.NewHandler(repo)

	created, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "repeated"), projecttest.Name(t, "Repeated"), projecttest.TargetPattern(t, "//r/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, created))
	command, err := updatelanguages.NewCommand(testTenantID.String(), created.ID().String(), []string{"go", "Go"})
	require.NoError(t, err)

	_, err = handler.Execute(ctx, command)
	require.NoError(t, err)

	found, err := repo.FindByID(ctx, testTenantID, created.ID())
	require.NoError(t, err)
	require.Len(t, found.Languages(), 1)
	assert.Equal(t, "go", found.Languages()[0].String())
}
