package create_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/create"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

func TestHandlerExecuteSuccessful(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	handler := create.NewHandler(repo)

	result, err := handler.Execute(context.Background(), mustCommand(t, "monorepo"))
	require.NoError(t, err)

	assert.Equal(t, "monorepo", result.Name)
	require.Len(t, result.Events, 1)
	assert.Equal(t, gavelspaceagg.EventNameCreated, result.Events[0].Name)
	stored, err := repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "monorepo"))
	require.NoError(t, err)
	assert.Empty(t, stored.Projects())
}

func TestCreatingAGavelspaceThatExistsIsRefusedAndKeepsItsProjects(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	project := projectvo.NewProjectID(uuid.New())
	repo.Seed(t, testTenantID, "monorepo", project)
	handler := create.NewHandler(repo)

	_, err := handler.Execute(context.Background(), mustCommand(t, "monorepo"))

	require.ErrorIs(t, err, gavelspaceagg.ErrNameTaken)
	stored, err := repo.FindByName(context.Background(), testTenantID, projecttest.GavelspaceID(t, "monorepo"))
	require.NoError(t, err)
	require.Len(t, stored.Projects(), 1)
	assert.True(t, project.Equal(stored.Projects()[0]))
}

func TestTwoCreatedAtOnceLeaveOneAndRefuseTheOther(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	handler := create.NewHandler(repo)
	errs := make(chan error, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := handler.Execute(context.Background(), mustCommand(t, "monorepo"))
			errs <- err
		}()
	}
	group.Wait()
	close(errs)

	refused := 0
	for err := range errs {
		if err != nil {
			require.ErrorIs(t, err, gavelspaceagg.ErrNameTaken)
			refused++
		}
	}
	assert.Equal(t, 1, refused)
}

func TestHandlerExecuteSaveErrorPropagated(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	repo.SaveErr = errors.New("disk full")
	handler := create.NewHandler(repo)

	_, err := handler.Execute(context.Background(), mustCommand(t, "monorepo"))

	require.ErrorContains(t, err, "disk full")
}

func TestHandlerExecuteInvalidName(t *testing.T) {
	repo := projecttest.NewGavelspaceRepository()
	handler := create.NewHandler(repo)

	_, err := handler.Execute(context.Background(), create.Command{})

	require.Error(t, err)
}

func TestNewHandlerRejectsNilDependency(t *testing.T) {
	assert.Panics(t, func() { create.NewHandler(nil) })
}

func mustCommand(t *testing.T, name string) create.Command {
	t.Helper()
	cmd, err := create.NewCommand(testTenant, name)
	require.NoError(t, err)
	return cmd
}
