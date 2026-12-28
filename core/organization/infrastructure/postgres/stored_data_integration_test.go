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

func TestStoredPeopleAndOrganizationsThatCannotBeRebuiltAreAFaultOfTheServer(t *testing.T) {
	ctx := context.Background()
	type stored struct {
		organization tenantagg.Tenant
		person       useragg.User
	}
	people := map[string]func(*database.DB, stored) error{
		"user by id": func(db *database.DB, s stored) error {
			_, err := pgorg.NewUserRepo(db).ByID(ctx, s.person.ID())
			return err
		},
		"user by email": func(db *database.DB, s stored) error {
			_, err := pgorg.NewUserRepo(db).ByEmail(ctx, s.organization.ID(), s.person.Email())
			return err
		},
		"change member": func(db *database.DB, s stored) error {
			return pgorg.NewUserRepo(db).ChangeMember(ctx, s.organization.ID(), s.person.ID(), func(*useragg.User, uservo.OtherAdministrators) error { return nil })
		},
	}
	organizations := map[string]func(*database.DB, stored) error{
		"organization by id": func(db *database.DB, s stored) error {
			_, err := pgorg.NewTenantRepo(db).ByID(ctx, s.organization.ID())
			return err
		},
		"organization by slug": func(db *database.DB, s stored) error {
			_, err := pgorg.NewTenantRepo(db).BySlug(ctx, s.organization.Slug())
			return err
		},
	}
	cases := []struct {
		breakage  string
		statement string
		reads     map[string]func(*database.DB, stored) error
	}{
		{"a person without a name", `UPDATE iam_users SET display_name = ''`, people},
		{"a person with an unknown role", `ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check; UPDATE iam_users SET role = 'owner'`, people},
		{"an organization without a name", `UPDATE iam_tenants SET display_name = ''`, organizations},
	}
	for _, scenario := range cases {
		for name, read := range scenario.reads {
			t.Run(scenario.breakage+" through "+name, func(t *testing.T) {
				db := setupDB(t)
				t.Cleanup(func() {
					_, restoreErr := db.ExecContext(ctx, `TRUNCATE iam_users CASCADE`)
					require.NoError(t, restoreErr)
					_, restoreErr = db.ExecContext(ctx, `ALTER TABLE iam_users DROP CONSTRAINT IF EXISTS iam_users_role_check; ALTER TABLE iam_users ADD CONSTRAINT iam_users_role_check CHECK (role IN ('admin','maintainer','viewer'))`)
					require.NoError(t, restoreErr)
				})
				organization := seedTenant(t, db, "acme")
				person := seedUser(t, db, organization.ID(), "alice@example.com")
				_, err := db.ExecContext(ctx, scenario.statement)
				require.NoError(t, err)

				err = read(db, stored{organization: organization, person: person})

				require.Error(t, err)
				assert.Equal(t, failure.Internal, failure.Of(err))
			})
		}
	}
}
