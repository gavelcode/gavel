package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/memberview"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func seedPending(t *testing.T, store *database.DB, tenantID tenantvo.TenantID, emailRaw string, createdAt time.Time) useragg.User {
	t.Helper()
	pending, err := useragg.NewPendingUser(tenantID, organizationtest.UserEmail(t, emailRaw), organizationtest.UserDisplayName(t, "Newcomer"), uservo.RoleViewer, createdAt)
	require.NoError(t, err)
	pending.ClearEvents()
	require.NoError(t, pgorg.NewUserRepo(store).Save(context.Background(), pending))
	return pending
}

func TestMemberLookupAnswersTheSameWhicheverQuestionAsksIt(t *testing.T) {
	store := setupDB(t)
	acme := seedTenant(t, store, "acme")
	admin := seedUser(t, store, acme.ID(), "admin@acme.com")
	lookup := pgorg.NewMemberLookup(store)
	ctx := context.Background()

	byID, err := lookup.ByID(ctx, admin.ID())
	require.NoError(t, err)
	byEmail, err := lookup.ByTenantAndEmail(ctx, acme.ID(), admin.Email())
	require.NoError(t, err)
	bySlug, err := lookup.BySlugAndEmail(ctx, acme.Slug(), admin.Email())
	require.NoError(t, err)

	assert.Equal(t, byID, byEmail)
	assert.Equal(t, byID, bySlug)
	assert.Equal(t, admin.ID().String(), byID.UserID)
	assert.Equal(t, acme.ID().String(), byID.TenantID)
	assert.Equal(t, "admin@acme.com", byID.Email)
	assert.Equal(t, "Alice", byID.DisplayName)
	assert.Equal(t, "admin", byID.Role)
	assert.Equal(t, "Display acme", byID.OrganizationName)
	assert.True(t, byID.Admitted)
	assert.True(t, byID.PersonActive)
	assert.True(t, byID.OrganizationActive)
	assert.False(t, byID.Pending)
	assert.True(t, byID.ActiveSince.Equal(testTime))
}

func TestMemberLookupDoesNotAdmitAPendingMemberNorAnyoneOfASuspendedOrganization(t *testing.T) {
	store := setupDB(t)
	acme := seedTenant(t, store, "acme")
	person := seedPending(t, store, acme.ID(), "new@acme.com", testTime.Add(time.Hour))
	lookup := pgorg.NewMemberLookup(store)
	ctx := context.Background()

	pending, err := lookup.ByID(ctx, person.ID())
	require.NoError(t, err)
	assert.False(t, pending.Admitted)
	assert.True(t, pending.Pending)
	assert.True(t, pending.ActiveSince.Equal(testTime.Add(time.Hour)))

	admin := seedUser(t, store, acme.ID(), "admin@acme.com")
	_, err = store.ExecContext(ctx, `UPDATE iam_tenants SET status = 'suspended', active_since = ?`, testTime.Add(2*time.Hour))
	require.NoError(t, err)
	suspended, err := lookup.ByID(ctx, admin.ID())
	require.NoError(t, err)
	assert.False(t, suspended.Admitted)
	assert.False(t, suspended.OrganizationActive)
	assert.True(t, suspended.PersonActive)
	assert.True(t, suspended.ActiveSince.Equal(testTime.Add(2*time.Hour)))
}

func TestMemberLookupSaysWhichPartIsMissing(t *testing.T) {
	store := setupDB(t)
	acme := seedTenant(t, store, "acme")
	admin := seedUser(t, store, acme.ID(), "admin@acme.com")
	lookup := pgorg.NewMemberLookup(store)
	ctx := context.Background()
	stranger, err := uservo.NewEmail("nobody@acme.com")
	require.NoError(t, err)
	otherSlug, err := tenantvo.NewSlug("other")
	require.NoError(t, err)

	_, err = lookup.ByID(ctx, uservo.NewUserID(uuid.New()))
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
	_, err = lookup.ByTenantAndEmail(ctx, tenantvo.NewTenantID(uuid.New()), admin.Email())
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
	_, err = lookup.BySlugAndEmail(ctx, acme.Slug(), stranger)
	require.ErrorIs(t, err, memberview.ErrUserNotFound)
	_, err = lookup.BySlugAndEmail(ctx, otherSlug, admin.Email())
	require.ErrorIs(t, err, memberview.ErrTenantNotFound)
}

func TestMemberLookupCountsThePeopleOfTheOrganization(t *testing.T) {
	store := setupDB(t)
	acme := seedTenant(t, store, "acme")
	elsewhere := seedTenant(t, store, "elsewhere")
	seedUser(t, store, acme.ID(), "admin@acme.com")
	seedUser(t, store, acme.ID(), "second@acme.com")
	seedUser(t, store, elsewhere.ID(), "stranger@elsewhere.com")
	empty := seedTenant(t, store, "empty")
	lookup := pgorg.NewMemberLookup(store)
	otherSlug, err := tenantvo.NewSlug("other")
	require.NoError(t, err)

	census, err := lookup.Population(context.Background(), acme.Slug())
	require.NoError(t, err)
	nobody, err := lookup.Population(context.Background(), empty.Slug())
	require.NoError(t, err)
	_, missing := lookup.Population(context.Background(), otherSlug)

	assert.Equal(t, acme.ID().String(), census.TenantID)
	assert.Equal(t, 2, census.Members)
	assert.Equal(t, 0, nobody.Members)
	require.ErrorIs(t, missing, memberview.ErrTenantNotFound)
}

func TestMemberLookupFailsAsTheServerWhenWhatIsStoredCannotBeRebuilt(t *testing.T) {
	cases := map[string]string{
		"a person without a name":        `UPDATE iam_users SET display_name = ''`,
		"a person with an unknown role":  `ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check; UPDATE iam_users SET role = 'owner'`,
		"an organization without a name": `UPDATE iam_tenants SET display_name = ''`,
	}
	for breakage, statement := range cases {
		t.Run(breakage, func(t *testing.T) {
			store := setupDB(t)
			t.Cleanup(func() {
				_, restoreErr := store.ExecContext(context.Background(), `TRUNCATE iam_users CASCADE`)
				require.NoError(t, restoreErr)
				_, restoreErr = store.ExecContext(context.Background(), `ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check; ALTER TABLE iam_users ADD CONSTRAINT iam_users_role_check CHECK (role IN ('admin','maintainer','viewer'))`)
				require.NoError(t, restoreErr)
			})
			acme := seedTenant(t, store, "acme")
			admin := seedUser(t, store, acme.ID(), "admin@acme.com")
			_, err := store.ExecContext(context.Background(), statement)
			require.NoError(t, err)
			lookup := pgorg.NewMemberLookup(store)

			_, byID := lookup.ByID(context.Background(), admin.ID())
			_, byEmail := lookup.ByTenantAndEmail(context.Background(), acme.ID(), admin.Email())
			_, bySlug := lookup.BySlugAndEmail(context.Background(), acme.Slug(), admin.Email())

			for _, err := range []error{byID, byEmail, bySlug} {
				require.Error(t, err)
				assert.Equal(t, failure.Internal, failure.Of(err))
			}
		})
	}
}
