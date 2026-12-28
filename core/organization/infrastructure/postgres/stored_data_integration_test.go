package postgres_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tenantagg "github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

type storedPeople struct {
	organization tenantagg.Tenant
	person       useragg.User
}

func requireInternal(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func TestStoredPeopleAndOrganizationsThatCannotBeRebuiltAreAFaultOfTheServer(t *testing.T) {
	people := map[string]func(*testing.T, *database.DB, storedPeople){
		"user by id": func(t *testing.T, testDB *database.DB, stored storedPeople) {
			t.Helper()
			_, err := pgorg.NewUserRepo(testDB).ByID(context.Background(), stored.person.ID())
			requireInternal(t, err)
		},
		"user by email": func(t *testing.T, testDB *database.DB, stored storedPeople) {
			t.Helper()
			_, err := pgorg.NewUserRepo(testDB).ByEmail(context.Background(), stored.organization.ID(), stored.person.Email())
			requireInternal(t, err)
		},
		"change member": func(t *testing.T, testDB *database.DB, stored storedPeople) {
			t.Helper()
			err := pgorg.NewUserRepo(testDB).ChangeMember(context.Background(), stored.organization.ID(), stored.person.ID(), func(*useragg.User, uservo.OtherAdministrators) error { return nil })
			requireInternal(t, err)
		},
	}
	organizations := map[string]func(*testing.T, *database.DB, storedPeople){
		"organization by id": func(t *testing.T, testDB *database.DB, stored storedPeople) {
			t.Helper()
			_, err := pgorg.NewTenantRepo(testDB).ByID(context.Background(), stored.organization.ID())
			requireInternal(t, err)
		},
		"organization by slug": func(t *testing.T, testDB *database.DB, stored storedPeople) {
			t.Helper()
			_, err := pgorg.NewTenantRepo(testDB).BySlug(context.Background(), stored.organization.Slug())
			requireInternal(t, err)
		},
	}
	cases := []struct {
		breakage  string
		statement string
		reads     map[string]func(*testing.T, *database.DB, storedPeople)
	}{
		{"a person without a name", `UPDATE iam_users SET display_name = ''`, people},
		{"a person with an unknown role", `ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check; UPDATE iam_users SET role = 'owner'`, people},
		{"an organization without a name", `UPDATE iam_tenants SET display_name = ''`, organizations},
	}
	for _, scenario := range cases {
		for name, read := range scenario.reads {
			t.Run(scenario.breakage+" through "+name, func(t *testing.T) {
				testDB := setupDB(t)
				t.Cleanup(func() {
					_, restoreErr := testDB.ExecContext(context.Background(), `TRUNCATE iam_users CASCADE`)
					require.NoError(t, restoreErr)
					_, restoreErr = testDB.ExecContext(context.Background(), `ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check; ALTER TABLE iam_users ADD CONSTRAINT iam_users_role_check CHECK (role IN ('admin','maintainer','viewer'))`)
					require.NoError(t, restoreErr)
				})
				organization := seedTenant(t, testDB, "acme")
				person := seedUser(t, testDB, organization.ID(), "alice@example.com")
				_, err := testDB.ExecContext(context.Background(), scenario.statement)
				require.NoError(t, err)

				read(t, testDB, storedPeople{organization: organization, person: person})
			})
		}
	}
}
