package population_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/memberview"
	"github.com/usegavel/gavel/core/organization/application/population"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

func TestExecuteCountsThePeopleOfAnOrganizationWhoeverTheyAre(t *testing.T) {
	tenants := memorg.NewTenantRepository()
	users := memorg.NewUserRepository()
	home, err := tenant.NewTenant(organizationtest.TenantSlug(t, "acme"), organizationtest.TenantDisplayName(t, "Acme"), testTime)
	require.NoError(t, err)
	require.NoError(t, tenants.Save(context.Background(), home))
	handler := population.NewHandler(memorg.NewMemberLookup(tenants, users))
	query, err := population.NewQuery("acme")
	require.NoError(t, err)

	empty, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.Equal(t, home.ID().String(), empty.TenantID)
	assert.Equal(t, 0, empty.Members)

	pending, err := user.NewPendingUser(home.ID(), organizationtest.UserEmail(t, "a@acme.test"), organizationtest.UserDisplayName(t, "A"), uservo.RoleAdmin, testTime)
	require.NoError(t, err)
	require.NoError(t, users.Save(context.Background(), pending))
	one, err := handler.Execute(context.Background(), query)
	require.NoError(t, err)
	assert.Equal(t, 1, one.Members)
}

func TestExecuteSaysWhenTheOrganizationDoesNotExist(t *testing.T) {
	handler := population.NewHandler(memorg.NewMemberLookup(memorg.NewTenantRepository(), memorg.NewUserRepository()))
	query, err := population.NewQuery("nowhere")
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), query)

	require.ErrorIs(t, err, memberview.ErrTenantNotFound)
}

func TestNewQueryRefusesWhatIsNotASlug(t *testing.T) {
	_, err := population.NewQuery(" ")
	require.ErrorIs(t, err, population.ErrInvalidQuery)
	_, err = population.NewQuery("Not A Slug!")
	require.ErrorIs(t, err, population.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNilFinder(t *testing.T) {
	assert.Panics(t, func() { population.NewHandler(nil) })
}
