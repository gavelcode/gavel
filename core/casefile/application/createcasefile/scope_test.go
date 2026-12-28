package createcasefile_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
)

func TestExecuteKeepsTheScopeTheRunLookedAt(t *testing.T) {
	caseFiles, policies := setup(t)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), seededProjectID(t, policies).String(), "abc123", "main", testTime,
		createcasefile.WithScope("//backend/...", []string{"//backend/legacy/..."}))
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	id, err := casefilevo.ParseCaseFileID(result.CaseFileID)
	require.NoError(t, err)
	stored, err := caseFiles.FindByID(context.Background(), testTenantExternal, id)
	require.NoError(t, err)
	scope, looked := stored.Scope()
	require.True(t, looked)
	assert.Equal(t, "//backend/...", scope.Pattern().String())
	require.Len(t, scope.Excludes(), 1)
	assert.Equal(t, "//backend/legacy/...", scope.Excludes()[0].String())
}

func TestExecuteWithoutAScopeLooksAtEverything(t *testing.T) {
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
	_, looked := stored.Scope()
	assert.False(t, looked)
}

func TestNewCommandRejectsAScopeThatCannotBeRead(t *testing.T) {
	for name, scope := range map[string]createcasefile.Option{
		"an empty pattern":           createcasefile.WithScope("", nil),
		"a pattern that is no label": createcasefile.WithScope("backend", nil),
		"an exclude outside":         createcasefile.WithScope("//backend/...", []string{"//frontend/..."}),
		"an empty exclude":           createcasefile.WithScope("//backend/...", []string{""}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := createcasefile.NewCommand(testTenantExternal.String(), "6f9619ff-8b86-d011-b42d-00c04fc964ff", "abc", "main", testTime, scope)

			require.ErrorIs(t, err, createcasefile.ErrInvalidCommand)
		})
	}
}
