package createcasefile_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/application/apperr"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenantExternal = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

var testTime = time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC)

func TestExecutePersistsEmptyCaseFile(t *testing.T) {
	caseFiles, policies := setup(t)

	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(
		testTenantExternal.String(),
		seededProjectID(t, policies).String(),
		"abc123",
		"main",
		testTime,
	)
	require.NoError(t, err)

	res, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	require.NotEmpty(t, res.CaseFileID)
	require.Len(t, res.Events, 1, "the CaseFileOpened domain event should be drained")

	id, err := uuid.Parse(res.CaseFileID)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, id)
}

func TestExecuteAbsoluteOption(t *testing.T) {
	caseFiles, policies := setup(t)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})

	cmd, err := createcasefile.NewCommand(
		testTenantExternal.String(),
		seededProjectID(t, policies).String(),
		"abc123",
		"main",
		testTime,
		createcasefile.WithAbsolute(),
	)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	id, err := casefilevo.ParseCaseFileID(result.CaseFileID)
	require.NoError(t, err)
	stored, err := caseFiles.FindByID(context.Background(), testTenantExternal, id)
	require.NoError(t, err)
	assert.True(t, stored.IsAbsolute())
}

func TestExecuteIsNotAbsoluteByDefault(t *testing.T) {
	caseFiles, policies := setup(t)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), seededProjectID(t, policies).String(), "abc123", "main", testTime)
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	id, err := casefilevo.ParseCaseFileID(result.CaseFileID)
	require.NoError(t, err)
	stored, err := caseFiles.FindByID(context.Background(), testTenantExternal, id)
	require.NoError(t, err)
	assert.False(t, stored.IsAbsolute())
}

func TestExecuteProjectNotFound(t *testing.T) {
	caseFiles, policies := setup(t)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})

	cmd, err := createcasefile.NewCommand(
		testTenantExternal.String(),
		valueobjects.NewProjectID(uuid.New()).String(),
		"abc123",
		"main",
		testTime,
	)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load judging policy")
	assert.Equal(t, apperr.NotFound, apperr.Of(err))
}

func TestNewHandlerPanicsOnNilCaseFiles(t *testing.T) {
	_, policies := setup(t)
	assert.Panics(t, func() { createcasefile.NewHandler(nil, policies, casefilememory.LocalRegistry{}) })
}

func TestNewHandlerPanicsOnNilPolicies(t *testing.T) {
	caseFiles, _ := setup(t)
	assert.Panics(t, func() { createcasefile.NewHandler(caseFiles, nil, casefilememory.LocalRegistry{}) })
}

func TestNewCommandRejectsInvalidInputs(t *testing.T) {
	_, err := createcasefile.NewCommand("", "proj", "abc", "main", testTime)
	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)

	_, err = createcasefile.NewCommand("t", "", "abc", "main", testTime)
	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)

	_, err = createcasefile.NewCommand("t", "p", "", "main", testTime)
	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)

	_, err = createcasefile.NewCommand("t", "p", "abc", "", testTime)
	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)

	_, err = createcasefile.NewCommand("t", "p", "abc", "main", time.Time{})
	require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)
}

func setup(t *testing.T) (*casefilememory.CaseFileRepository, *fakePolicies) {
	t.Helper()
	return casefilememory.NewCaseFileRepository(), newFakePolicies()
}

func seededProjectID(t *testing.T, policies *fakePolicies) valueobjects.ProjectID {
	t.Helper()
	projectID := valueobjects.NewProjectID(uuid.New())
	policies.seed(t, projectID)
	return projectID
}

func TestExecutePolicyLookupFailurePropagates(t *testing.T) {
	caseFiles, policies := setup(t)
	policies.err = errors.New("policy source down")
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), uuid.NewString(), "abc123", "main", testTime)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.ErrorIs(t, err, policies.err)
}
