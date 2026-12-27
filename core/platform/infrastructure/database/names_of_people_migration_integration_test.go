package database_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
)

const namesOfPeopleMigrationDatabase = "test_names_of_people_migration"

func TestNamesOfPeopleAndOrganizationsOfBeforeAreCleanedAndStayReadable(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, namesOfPeopleMigrationDatabase)
	_, err := provider.UpTo(ctx, 31)
	require.NoError(t, err)
	createdAt := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		stored string
		want   string
	}{
		{"Ana", "Ana"},
		{"  Ana  ", "Ana"},
		{"Ana\nBob\x07", "Ana Bob"},
		{"\x01\x1f\x7f\u0085", ""},
		{"\u00d1and\u00fa\ttab", "\u00d1and\u00fa tab"},
		{strings.Repeat("x", 900000), strings.Repeat("x", 100)},
		{strings.Repeat("y", 99) + "\n" + "z", strings.Repeat("y", 99)},
	}
	tenants := make([]uuid.UUID, 0, len(cases))
	people := make([]uuid.UUID, 0, len(cases))
	slugs := make([]string, 0, len(cases))
	for index, each := range cases {
		tenantID, personID := uuid.New(), uuid.New()
		slug := "acme-" + strings.Repeat("a", index+1)
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES ($1, $2, $3, 'active', $4)`,
			tenantID, slug, each.stored, createdAt)
		require.NoError(t, err)
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO iam_users (id, tenant_id, email, display_name, role, is_active, created_at, active_since)
			 VALUES ($1, $2, 'person@acme.test', $3, 'viewer', true, $4, $4)`,
			personID, tenantID, each.stored, createdAt)
		require.NoError(t, err)
		tenants, people, slugs = append(tenants, tenantID), append(people, personID), append(slugs, slug)
	}

	_, err = provider.UpTo(ctx, 32)
	require.NoError(t, err)

	tenantRepo := pgorg.NewTenantRepo(migrated)
	userRepo := pgorg.NewUserRepo(migrated)
	for index, each := range cases {
		wantOrganization, wantPerson := each.want, each.want
		if each.want == "" {
			wantOrganization, wantPerson = slugs[index], "user"
		}
		found, findErr := tenantRepo.ByID(ctx, tenantvo.NewTenantID(tenants[index]))
		require.NoError(t, findErr, "organization %d is still read", index)
		assert.Equal(t, wantOrganization, found.DisplayName(), "name of organization %d", index)
		person, findErr := userRepo.ByID(ctx, uservo.NewUserID(people[index]))
		require.NoError(t, findErr, "person %d is still read", index)
		assert.Equal(t, wantPerson, person.DisplayName(), "name of person %d", index)
	}
}
