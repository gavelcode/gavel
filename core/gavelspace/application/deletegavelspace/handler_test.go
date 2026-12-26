package deletegavelspace_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/deletegavelspace"
	gavelspaceagg "github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))

func TestNewCommandRefusesWhatCannotNameAGavelspace(t *testing.T) {
	for name, input := range map[string]string{"empty": "", "blank": "  ", "dots": "..", "line break": "a\nb"} {
		t.Run(name, func(t *testing.T) {
			_, err := deletegavelspace.NewCommand(testTenant, input)

			require.ErrorIs(t, err, deletegavelspace.ErrInvalidCommand)
		})
	}
	_, err := deletegavelspace.NewCommand("not-a-uuid", "alpha")
	require.ErrorIs(t, err, deletegavelspace.ErrInvalidCommand)
	_, err = deletegavelspace.NewCommand("", "alpha")
	require.ErrorIs(t, err, deletegavelspace.ErrInvalidCommand)
}

func TestHandlerDeletesTheGavelspaceAndNothingElse(t *testing.T) {
	repo := gavelspacetest.NewRepository()
	repo.Seed(t, testTenantID, "one", projectvo.NewProjectID(uuid.New()))
	repo.Seed(t, testTenantID, "two")
	cmd, err := deletegavelspace.NewCommand(testTenant, "one")
	require.NoError(t, err)

	_, err = deletegavelspace.NewHandler(repo).Execute(context.Background(), cmd)

	require.NoError(t, err)
	_, err = repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, "one"))
	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	_, err = repo.FindByName(context.Background(), testTenantID, gavelspacetest.ID(t, "two"))
	require.NoError(t, err)
}

func TestHandlerOfAGavelspaceThatIsNotThereIsNotFound(t *testing.T) {
	cmd, err := deletegavelspace.NewCommand(testTenant, "one")
	require.NoError(t, err)

	_, err = deletegavelspace.NewHandler(gavelspacetest.NewRepository()).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
}

func TestNewHandlerRejectsNilDependency(t *testing.T) {
	assert.Panics(t, func() { deletegavelspace.NewHandler(nil) })
}
