package createcasefile_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

type fakeGavelspaces struct {
	err     error
	asked   []string
	project string
}

func (f *fakeGavelspaces) Execute(_ context.Context, query checkgavelspace.Query) error {
	f.asked = append(f.asked, query.Gavelspace())
	f.project = query.ProjectID().String()
	return f.err
}

type countingSaves struct {
	*casefilememory.CaseFileRepository
	saved int
}

func (c *countingSaves) Save(ctx context.Context, toSave casefileagg.CaseFile) error {
	c.saved++
	if err := c.CaseFileRepository.Save(ctx, toSave); err != nil {
		return fmt.Errorf("save the case file: %w", err)
	}
	return nil
}

func opening(t *testing.T, projectID string, opts ...createcasefile.Option) createcasefile.Command {
	t.Helper()
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), projectID, "abc123", "main", testTime, opts...)
	require.NoError(t, err)
	return cmd
}

func TestExecuteChecksTheGavelspaceTheClientSaysBeforeOpeningTheRun(t *testing.T) {
	caseFiles, policies := setup(t)
	gavelspaces := &fakeGavelspaces{}
	projectID := seededProjectID(t, policies).String()

	res, err := createcasefile.NewHandler(caseFiles, policies, gavelspaces).Execute(context.Background(), opening(t, projectID, createcasefile.WithGavelspace(" shop ")))

	require.NoError(t, err)
	require.NotEmpty(t, res.CaseFileID)
	assert.Equal(t, []string{"shop"}, gavelspaces.asked)
	assert.Equal(t, projectID, gavelspaces.project)
}

func TestExecuteRefusesAProjectOfAnotherGavelspaceAndStoresNothing(t *testing.T) {
	memoryFiles, policies := setup(t)
	caseFiles := &countingSaves{CaseFileRepository: memoryFiles}
	refusal := failure.New("the project core of this organization belongs to the gavelspace shop", failure.Conflict)
	gavelspaces := &fakeGavelspaces{err: refusal}
	projectID := seededProjectID(t, policies).String()

	_, err := createcasefile.NewHandler(caseFiles, policies, gavelspaces).Execute(context.Background(), opening(t, projectID, createcasefile.WithGavelspace("store")))

	require.ErrorIs(t, err, refusal)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.Zero(t, caseFiles.saved)
}

func TestExecuteDoesNotOpenTheRunWhenItCannotTellWhoOwnsTheProject(t *testing.T) {
	caseFiles, policies := setup(t)
	gavelspaces := &fakeGavelspaces{err: errors.New("store down")}
	projectID := seededProjectID(t, policies).String()

	_, err := createcasefile.NewHandler(caseFiles, policies, gavelspaces).Execute(context.Background(), opening(t, projectID, createcasefile.WithGavelspace("shop")))

	require.ErrorContains(t, err, "store down")
	require.ErrorContains(t, err, "check the gavelspace of the run")
}

func TestExecuteWithoutAGavelspaceChecksNothing(t *testing.T) {
	caseFiles, policies := setup(t)
	gavelspaces := &fakeGavelspaces{err: errors.New("must not be asked")}

	_, err := createcasefile.NewHandler(caseFiles, policies, gavelspaces).Execute(context.Background(), opening(t, seededProjectID(t, policies).String()))

	require.NoError(t, err)
	assert.Empty(t, gavelspaces.asked)
}

func TestNewCommandRefusesABlankGavelspace(t *testing.T) {
	_, err := createcasefile.NewCommand(testTenantExternal.String(), uuid.NewString(), "abc123", "main", testTime, createcasefile.WithGavelspace("   "))

	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)
}

func TestNewHandlerPanicsOnNilGavelspaces(t *testing.T) {
	caseFiles, policies := setup(t)

	assert.Panics(t, func() { createcasefile.NewHandler(caseFiles, policies, nil) })
}
