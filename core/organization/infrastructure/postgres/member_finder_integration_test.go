package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/listmembers"
	useragg "github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pgorg "github.com/usegavel/gavel/core/organization/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/organizationtest"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
)

func addMember(t *testing.T, store *database.DB, tenantID tenantvo.TenantID, email, name string, role uservo.Role) useragg.User {
	t.Helper()
	created, err := useragg.NewUser(tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, name), role, testTime)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, pgorg.NewUserRepo(store).Save(context.Background(), created))
	return created
}

func findEmails(t *testing.T, finder *pgorg.MemberFinder, tenantID tenantvo.TenantID, text string, limit, offset int) ([]string, int) {
	t.Helper()
	found, total, err := finder.Find(context.Background(), tenantID, text, limit, offset)
	require.NoError(t, err)
	emails := make([]string, 0, len(found))
	for _, member := range found {
		emails = append(emails, member.Email)
	}
	return emails, total
}

func TestMemberFinderListsThePeopleOfTheOrganizationWithWhatTheListShows(t *testing.T) {
	store := setupDB(t)
	tenant := seedTenant(t, store, "acme")
	elsewhere := seedTenant(t, store, "elsewhere")
	alice := addMember(t, store, tenant.ID(), "alice@example.com", "Alice", uservo.RoleMaintainer)
	addMember(t, store, elsewhere.ID(), "stranger@example.com", "Stranger", uservo.RoleViewer)

	found, total, err := pgorg.NewMemberFinder(store).Find(context.Background(), tenant.ID(), "", 50, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, found, 1)
	assert.Equal(t, listmembers.Member{
		UserID: alice.ID().String(), Email: "alice@example.com", DisplayName: "Alice", Role: "maintainer", IsActive: true,
		CreatedAt: found[0].CreatedAt,
	}, found[0])
	assert.True(t, found[0].CreatedAt.Equal(testTime))
}

func TestMemberFinderOrdersPagesAndCounts(t *testing.T) {
	store := setupDB(t)
	tenant := seedTenant(t, store, "acme")
	for _, email := range []string{"c@example.com", "a@example.com", "e@example.com", "b@example.com", "d@example.com"} {
		addMember(t, store, tenant.ID(), email, "Person", uservo.RoleViewer)
	}
	finder := pgorg.NewMemberFinder(store)

	first, total := findEmails(t, finder, tenant.ID(), "", 2, 0)
	last, _ := findEmails(t, finder, tenant.ID(), "", 2, 4)
	beyond, beyondTotal := findEmails(t, finder, tenant.ID(), "", 2, 10)

	assert.Equal(t, []string{"a@example.com", "b@example.com"}, first)
	assert.Equal(t, 5, total)
	assert.Equal(t, []string{"e@example.com"}, last)
	assert.Empty(t, beyond)
	assert.Equal(t, 5, beyondTotal)
}

func TestMemberFinderFiltersByTextInTheEmailOrTheNameWithoutCaringForCase(t *testing.T) {
	store := setupDB(t)
	tenant := seedTenant(t, store, "acme")
	addMember(t, store, tenant.ID(), "alice@example.com", "Alice Liddell", uservo.RoleViewer)
	addMember(t, store, tenant.ID(), "bob@example.com", "Robert", uservo.RoleViewer)
	addMember(t, store, tenant.ID(), "carol@acme.io", "Carol", uservo.RoleViewer)
	finder := pgorg.NewMemberFinder(store)

	byName, nameTotal := findEmails(t, finder, tenant.ID(), "LIDDELL", 50, 0)
	byEmail, _ := findEmails(t, finder, tenant.ID(), "ACME", 50, 0)
	none, noneTotal := findEmails(t, finder, tenant.ID(), "nobody", 50, 0)

	assert.Equal(t, []string{"alice@example.com"}, byName)
	assert.Equal(t, 1, nameTotal)
	assert.Equal(t, []string{"carol@acme.io"}, byEmail)
	assert.Empty(t, none)
	assert.Equal(t, 0, noneTotal)
}

func TestMemberFinderTakesTheTextLiterallyAndNotAsAPattern(t *testing.T) {
	store := setupDB(t)
	tenant := seedTenant(t, store, "acme")
	addMember(t, store, tenant.ID(), "alice@example.com", "Alice", uservo.RoleViewer)
	addMember(t, store, tenant.ID(), "100%_sure@example.com", "Sure", uservo.RoleViewer)
	finder := pgorg.NewMemberFinder(store)

	for _, text := range []string{"%", "_", "%_", `\`} {
		found, _ := findEmails(t, finder, tenant.ID(), text, 50, 0)
		if text == `\` {
			assert.Empty(t, found, text)
			continue
		}
		assert.Equal(t, []string{"100%_sure@example.com"}, found, text)
	}
}

func TestMemberFinderListsWhoWasDeactivatedToo(t *testing.T) {
	store := setupDB(t)
	tenant := seedTenant(t, store, "acme")
	addMember(t, store, tenant.ID(), "keeps@example.com", "Keeps", uservo.RoleAdmin)
	gone := addMember(t, store, tenant.ID(), "gone@example.com", "Gone", uservo.RoleViewer)
	repo := pgorg.NewUserRepo(store)
	stored, err := repo.ByID(context.Background(), gone.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime.Add(time.Hour)))
	stored.ClearEvents()
	require.NoError(t, repo.Save(context.Background(), stored))

	found, total, err := pgorg.NewMemberFinder(store).Find(context.Background(), tenant.ID(), "gone", 50, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, found, 1)
	assert.False(t, found[0].IsActive)
}

func TestMemberFinderReturnsAnErrorWhenTheStoreFails(t *testing.T) {
	store := setupDB(t)
	tenant := seedTenant(t, store, "acme")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := pgorg.NewMemberFinder(store).Find(ctx, tenant.ID(), "", 50, 0)

	require.Error(t, err)
}
