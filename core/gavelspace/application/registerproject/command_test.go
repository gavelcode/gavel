package registerproject_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/registerproject"
)

func TestNewCommandRejectsEmptyGavelspaceName(t *testing.T) {
	_, err := registerproject.NewCommand(testTenant, "", testProject, "//svc/...")
	require.Error(t, err)
	assert.ErrorIs(t, err, registerproject.ErrInvalidCommand)
}

func TestNewCommandRejectsEmptyProjectID(t *testing.T) {
	_, err := registerproject.NewCommand(testTenant, "alpha", "", "//svc/...")
	require.Error(t, err)
	assert.ErrorIs(t, err, registerproject.ErrInvalidCommand)
}

func TestNewCommandRejectsEmptyTargetPattern(t *testing.T) {
	_, err := registerproject.NewCommand(testTenant, "alpha", testProject, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, registerproject.ErrInvalidCommand)
}

func TestNewCommandNamesTheProjectWhenItIsNotAnId(t *testing.T) {
	_, err := registerproject.NewCommand(testTenant, "alpha", "not-a-uuid", "//svc/...")

	require.ErrorIs(t, err, registerproject.ErrInvalidCommand)
	assert.ErrorContains(t, err, "project id")
}

func TestNewCommandNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := registerproject.NewCommand("not-a-uuid", "alpha", testProject, "//svc/...")

	require.ErrorIs(t, err, registerproject.ErrInvalidCommand)
	assert.ErrorContains(t, err, "tenant id")
}

func TestNewCommandRejectsEmptyTenant(t *testing.T) {
	_, err := registerproject.NewCommand("", "alpha", testProject, "//svc/...")
	require.Error(t, err)
	assert.ErrorIs(t, err, registerproject.ErrInvalidCommand)
}

const testProject = "33333333-3333-3333-3333-333333333333"
