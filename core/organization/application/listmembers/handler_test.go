package listmembers_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	memorg "github.com/usegavel/gavel/core/organization/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

var testTime = time.Date(2026, time.June, 4, 12, 0, 0, 0, time.UTC)

type directory struct {
	users    *memorg.UserRepository
	tenantID tenant.TenantID
	handler  *listmembers.Handler
}

func newDirectory(t *testing.T) directory {
	t.Helper()
	users := memorg.NewUserRepository()
	return directory{users: users, tenantID: tenant.NewTenantID(uuid.New()), handler: listmembers.NewHandler(memorg.NewMemberFinder(users))}
}

func (dir directory) add(t *testing.T, tenantID tenant.TenantID, email, name string, role uservo.Role, createdAt time.Time) user.User {
	t.Helper()
	created, err := user.NewUser(tenantID, organizationtest.UserEmail(t, email), organizationtest.UserDisplayName(t, name), role, createdAt)
	require.NoError(t, err)
	created.ClearEvents()
	require.NoError(t, dir.users.Save(context.Background(), created))
	return created
}

func (dir directory) list(t *testing.T, text string, limit, offset int) listmembers.Result {
	t.Helper()
	query, err := listmembers.NewQuery(dir.tenantID.String(), text, limit, offset)
	require.NoError(t, err)
	result, err := dir.handler.Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func emails(result listmembers.Result) []string {
	out := make([]string, 0, len(result.Members))
	for _, member := range result.Members {
		out = append(out, member.Email)
	}
	return out
}

func TestExecuteListsThePeopleOfTheOrganizationOnly(t *testing.T) {
	dir := newDirectory(t)
	alice := dir.add(t, dir.tenantID, "alice@example.com", "Alice", uservo.RoleAdmin, testTime)
	dir.add(t, tenant.NewTenantID(uuid.New()), "stranger@example.com", "Stranger", uservo.RoleViewer, testTime)

	result := dir.list(t, "", 50, 0)

	require.Len(t, result.Members, 1)
	assert.Equal(t, 1, result.Total)
	member := result.Members[0]
	assert.Equal(t, alice.ID().String(), member.UserID)
	assert.Equal(t, "alice@example.com", member.Email)
	assert.Equal(t, "Alice", member.DisplayName)
	assert.Equal(t, "admin", member.Role)
	assert.True(t, member.IsActive)
	assert.Equal(t, testTime, member.CreatedAt)
}

func TestExecuteListsWhoWasDeactivatedToo(t *testing.T) {
	dir := newDirectory(t)
	dir.add(t, dir.tenantID, "keeps@example.com", "Keeps", uservo.RoleAdmin, testTime)
	gone := dir.add(t, dir.tenantID, "gone@example.com", "Gone", uservo.RoleViewer, testTime.Add(time.Hour))
	stored, err := dir.users.ByID(context.Background(), gone.ID())
	require.NoError(t, err)
	require.NoError(t, stored.Deactivate(organizationtest.OtherAdministrators(t, 1), testTime))
	require.NoError(t, dir.users.Save(context.Background(), stored))

	result := dir.list(t, "", 50, 0)

	require.Len(t, result.Members, 2)
	assert.False(t, result.Members[0].IsActive)
	assert.True(t, result.Members[1].IsActive)
}

func TestExecuteOrdersByEmail(t *testing.T) {
	dir := newDirectory(t)
	dir.add(t, dir.tenantID, "carol@example.com", "Carol", uservo.RoleViewer, testTime)
	dir.add(t, dir.tenantID, "alice@example.com", "Alice", uservo.RoleViewer, testTime.Add(time.Hour))
	dir.add(t, dir.tenantID, "bob@example.com", "Bob", uservo.RoleViewer, testTime.Add(2*time.Hour))

	assert.Equal(t, []string{"alice@example.com", "bob@example.com", "carol@example.com"}, emails(dir.list(t, "", 50, 0)))
}

func TestExecuteFiltersByTextInTheEmailOrTheNameWithoutCaringForCase(t *testing.T) {
	dir := newDirectory(t)
	dir.add(t, dir.tenantID, "alice@example.com", "Alice Liddell", uservo.RoleViewer, testTime)
	dir.add(t, dir.tenantID, "bob@example.com", "Robert", uservo.RoleViewer, testTime)
	dir.add(t, dir.tenantID, "carol@acme.io", "Carol", uservo.RoleViewer, testTime)

	assert.Equal(t, []string{"alice@example.com"}, emails(dir.list(t, "LIDDELL", 50, 0)))
	assert.Equal(t, []string{"carol@acme.io"}, emails(dir.list(t, "ACME", 50, 0)))
	assert.Equal(t, []string{"bob@example.com"}, emails(dir.list(t, "  robert ", 50, 0)))
	assert.Empty(t, dir.list(t, "nobody", 50, 0).Members)
}

func TestExecuteTakesTheTextLiterallyAndNotAsAPattern(t *testing.T) {
	dir := newDirectory(t)
	dir.add(t, dir.tenantID, "alice@example.com", "Alice", uservo.RoleViewer, testTime)
	dir.add(t, dir.tenantID, "100%_sure@example.com", "Sure", uservo.RoleViewer, testTime)

	assert.Equal(t, []string{"100%_sure@example.com"}, emails(dir.list(t, "%_", 50, 0)))
	assert.Equal(t, []string{"100%_sure@example.com"}, emails(dir.list(t, "%", 50, 0)))
}

func TestExecutePagesAndSaysHowManyThereAre(t *testing.T) {
	dir := newDirectory(t)
	for _, email := range []string{"a@example.com", "b@example.com", "c@example.com", "d@example.com", "e@example.com"} {
		dir.add(t, dir.tenantID, email, "Person", uservo.RoleViewer, testTime)
	}

	first := dir.list(t, "", 2, 0)
	last := dir.list(t, "", 2, 4)
	beyond := dir.list(t, "", 2, 10)

	assert.Equal(t, []string{"a@example.com", "b@example.com"}, emails(first))
	assert.Equal(t, 5, first.Total)
	assert.Equal(t, []string{"e@example.com"}, emails(last))
	assert.Empty(t, beyond.Members)
	assert.Equal(t, 5, beyond.Total)
}

func TestNewQueryRejectsInvalidInputs(t *testing.T) {
	_, err := listmembers.NewQuery("", "", 10, 0)
	require.ErrorIs(t, err, listmembers.ErrInvalidQuery)
	_, err = listmembers.NewQuery("not-a-uuid", "", 10, 0)
	require.ErrorIs(t, err, listmembers.ErrInvalidQuery)
	_, err = listmembers.NewQuery(uuid.NewString(), "", 0, 0)
	require.ErrorIs(t, err, listmembers.ErrInvalidQuery)
	_, err = listmembers.NewQuery(uuid.NewString(), "", 10, -1)
	require.ErrorIs(t, err, listmembers.ErrInvalidQuery)
}

type downFinder struct{}

var errStoreDown = errors.New("the store is down")

func (downFinder) Find(context.Context, tenant.TenantID, string, int, int) ([]listmembers.Member, int, error) {
	return nil, 0, errStoreDown
}

func TestExecuteSaysWhatItWasDoingWhenTheStoreIsDown(t *testing.T) {
	query, err := listmembers.NewQuery(uuid.NewString(), "", 10, 0)
	require.NoError(t, err)

	_, err = listmembers.NewHandler(downFinder{}).Execute(context.Background(), query)

	require.ErrorIs(t, err, errStoreDown)
	assert.Contains(t, err.Error(), "list the members")
}

func TestNewHandlerPanicsOnNilFinder(t *testing.T) {
	assert.Panics(t, func() { listmembers.NewHandler(nil) })
}

func TestExecuteSaysWhoHasNoPasswordYet(t *testing.T) {
	dir := newDirectory(t)
	dir.add(t, dir.tenantID, "settled@example.com", "Settled", uservo.RoleViewer, testTime)
	pending, err := user.NewPendingUser(dir.tenantID, organizationtest.UserEmail(t, "waiting@example.com"), organizationtest.UserDisplayName(t, "Waiting"), uservo.RoleViewer, testTime)
	require.NoError(t, err)
	pending.ClearEvents()
	require.NoError(t, dir.users.Save(context.Background(), pending))

	result := dir.list(t, "", 10, 0)

	require.Len(t, result.Members, 2)
	assert.Equal(t, "settled@example.com", result.Members[0].Email)
	assert.False(t, result.Members[0].Pending)
	assert.Equal(t, "waiting@example.com", result.Members[1].Email)
	assert.True(t, result.Members[1].Pending)
	assert.False(t, result.Members[1].IsActive)
}
