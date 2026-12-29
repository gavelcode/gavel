package gavelspace_test

import (
	"testing"

	"github.com/usegavel/gavel/core/project/projecttest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
)

func TestProjectTakenErrorSaysWhichGavelspaceOwnsTheProject(t *testing.T) {
	project := newProjectID()

	err := gavelspaceagg.NewProjectTakenError(project, projecttest.GavelspaceID(t, "shop"))

	assert.Equal(t, "the project "+project.String()+" belongs to the gavelspace shop", err.Error())
	require.ErrorIs(t, err, gavelspaceagg.ErrProjectInAnotherGavelspace)
	assert.Equal(t, failure.Conflict, failure.Of(err))
}

func TestProjectTakenErrorCalledByAKeyNamesTheProjectByIt(t *testing.T) {
	err := gavelspaceagg.NewProjectTakenError(newProjectID(), projecttest.GavelspaceID(t, "shop")).Called("core")

	assert.Equal(t, "the project core belongs to the gavelspace shop", err.Error())
}
