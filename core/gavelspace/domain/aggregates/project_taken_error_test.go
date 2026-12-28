package aggregates_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

func TestProjectTakenErrorSaysWhichGavelspaceOwnsTheProject(t *testing.T) {
	project := newProjectID()

	err := gavelspaceagg.NewProjectTakenError(project, gavelspacetest.ID(t, "shop"))

	assert.Equal(t, "the project "+project.String()+" belongs to the gavelspace shop", err.Error())
	require.ErrorIs(t, err, gavelspaceagg.ErrProjectInAnotherGavelspace)
	assert.Equal(t, failure.Conflict, failure.Of(err))
}

func TestProjectTakenErrorCalledByAKeyNamesTheProjectByIt(t *testing.T) {
	err := gavelspaceagg.NewProjectTakenError(newProjectID(), gavelspacetest.ID(t, "shop")).Called("core")

	assert.Equal(t, "the project core belongs to the gavelspace shop", err.Error())
}
