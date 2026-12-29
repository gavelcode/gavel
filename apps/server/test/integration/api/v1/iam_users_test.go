package v1integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/organization/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/organization/organizationtest"
)

func TestCreateUser_Success(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodPost, "/admin/users", map[string]string{
		"email":        "newuser@example.com",
		"display_name": "New",
		"password":     "newpass!123",
		"role":         "maintainer",
	}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())

	var body struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.NotEmpty(t, body.ID)
	require.Equal(t, "newuser@example.com", body.Email)
	require.Equal(t, "maintainer", body.Role)
}

func TestCreateUser_RequiresAdmin(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, viewerEmail, viewerPassword)

	res := f.do(t, http.MethodPost, "/admin/users", map[string]string{
		"email":        "x@example.com",
		"display_name": "X",
		"password":     "passpass!",
	}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestCreateUser_DuplicateEmail(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodPost, "/admin/users", map[string]string{
		"email":        viewerEmail,
		"display_name": "dup",
		"password":     "passpass!",
		"role":         "viewer",
	}, cookie)
	require.Equal(t, http.StatusConflict, res.Code)
}

func TestARefusalHasTheTextOfTheApplicationInEveryInterface(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	stranger := "/admin/users/" + uuid.NewString()

	duplicate := fixture.mounted(t, http.MethodPost, "/admin/users", map[string]string{
		"email": viewerEmail, "display_name": "dup", "password": "passpass!", "role": "viewer",
	}, admin)
	changed := fixture.mounted(t, http.MethodPatch, stranger, map[string]any{"role": "viewer"}, admin)
	password := fixture.mounted(t, http.MethodPost, stranger+"/password", map[string]any{"password": "temporary-pass-9"}, admin)
	tokens := fixture.mounted(t, http.MethodGet, stranger+"/tokens", nil, admin)
	revoked := fixture.mounted(t, http.MethodDelete, stranger+"/tokens", nil, admin)

	require.Equal(t, http.StatusConflict, duplicate.Code, duplicate.Body.String())
	assert.Equal(t, "email already in use", titleOf(t, duplicate))
	require.Equal(t, http.StatusNotFound, changed.Code, changed.Body.String())
	assert.Equal(t, "user not found", titleOf(t, changed))
	for name, res := range map[string]*httptest.ResponseRecorder{"password": password, "tokens": tokens, "revoke them": revoked} {
		require.Equal(t, http.StatusNotFound, res.Code, name+": "+res.Body.String())
		assert.Equal(t, "member not found", titleOf(t, res), name)
	}
}

func TestCreateUser_Unauthenticated(t *testing.T) {
	f := newTestFixture(t)

	res := f.do(t, http.MethodPost, "/admin/users", map[string]string{
		"email":        "x@example.com",
		"display_name": "X",
		"password":     "passpass!",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, res.Code)
}

const (
	lastAdministrator = "the organization would be left without an administrator"
	ownPasswordText   = "your own password is changed with your own password change, which asks for the current password"
)

type person struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	IsActive    bool   `json:"is_active"`
	CreatedAt   string `json:"created_at"`
}

type problem struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func (f *testFixture) asAdmin(t *testing.T) credential {
	t.Helper()
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	return func(req *http.Request) { req.AddCookie(cookie) }
}

func (f *testFixture) mounted(t *testing.T, method, path string, body any, who credential) *httptest.ResponseRecorder {
	t.Helper()
	return callMounted(t, f.router, method, path, body, who)
}

func detailOf(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body problem
	mustDecode(t, res.Body.Bytes(), &body)
	return body.Detail
}

func titleOf(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var body problem
	mustDecode(t, res.Body.Bytes(), &body)
	return body.Title
}

func TestAdministratorsListThePeopleOfTheirOrganizationAndSearchThem(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)

	all := fixture.mounted(t, http.MethodGet, "/admin/users", nil, admin)
	require.Equal(t, http.StatusOK, all.Code, all.Body.String())
	var page struct {
		Items      []person `json:"items"`
		NextCursor *string  `json:"next_cursor"`
		Total      int      `json:"total"`
	}
	mustDecode(t, all.Body.Bytes(), &page)
	require.Len(t, page.Items, 2)
	assert.Equal(t, 2, page.Total)
	assert.Nil(t, page.NextCursor)
	assert.Equal(t, adminEmail, page.Items[0].Email)
	assert.Equal(t, "admin", page.Items[0].Role)
	assert.True(t, page.Items[0].IsActive)
	assert.NotEmpty(t, page.Items[0].CreatedAt)

	found := fixture.mounted(t, http.MethodGet, "/admin/users?q=VIEW", nil, admin)
	mustDecode(t, found.Body.Bytes(), &page)
	require.Len(t, page.Items, 1)
	assert.Equal(t, viewerEmail, page.Items[0].Email)

	first := fixture.mounted(t, http.MethodGet, "/admin/users?limit=1", nil, admin)
	mustDecode(t, first.Body.Bytes(), &page)
	require.Len(t, page.Items, 1)
	require.NotNil(t, page.NextCursor)
	assert.Equal(t, 2, page.Total)
	next := fixture.mounted(t, http.MethodGet, "/admin/users?limit=1&cursor="+*page.NextCursor, nil, admin)
	var second struct {
		Items      []person `json:"items"`
		NextCursor *string  `json:"next_cursor"`
	}
	mustDecode(t, next.Body.Bytes(), &second)
	require.Len(t, second.Items, 1)
	assert.Equal(t, viewerEmail, second.Items[0].Email)
	assert.Nil(t, second.NextCursor)
}

func TestTheListOfPeopleLeavesOutThoseOfAnotherOrganization(t *testing.T) {
	fixture := newTestFixture(t)
	fixture.otherOrganization(t)

	res := fixture.mounted(t, http.MethodGet, "/admin/users?q=stranger", nil, fixture.asAdmin(t))

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var page struct {
		Items []person `json:"items"`
		Total int      `json:"total"`
	}
	mustDecode(t, res.Body.Bytes(), &page)
	assert.Empty(t, page.Items)
	assert.Zero(t, page.Total)
}

func TestWhoMayNotManagePeopleIsToldWhichPermissionIsMissing(t *testing.T) {
	fixture := newTestFixture(t)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	asViewer := func(req *http.Request) { req.AddCookie(viewer) }
	target := fixture.admin.ID().String()

	for name, request := range map[string]struct{ method, path string }{
		"list":        {http.MethodGet, "/admin/users"},
		"change":      {http.MethodPatch, "/admin/users/" + target},
		"password":    {http.MethodPost, "/admin/users/" + target + "/password"},
		"tokens":      {http.MethodGet, "/admin/users/" + target + "/tokens"},
		"revoke them": {http.MethodDelete, "/admin/users/" + target + "/tokens"},
	} {
		t.Run(name, func(t *testing.T) {
			res := fixture.mounted(t, request.method, request.path, map[string]any{"role": "viewer"}, asViewer)

			assert.Equal(t, http.StatusForbidden, res.Code, res.Body.String())
			assert.Equal(t, "you may not manage people", detailOf(t, res))
		})
	}
}

func TestChangingARoleTakesEffectInTheSessionThePersonHasOpen(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	asViewer := func(req *http.Request) { req.AddCookie(viewer) }
	require.Equal(t, http.StatusForbidden, fixture.mounted(t, http.MethodPost, "/projects/x/pleadings", map[string]any{}, asViewer).Code)

	changed := fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.viewer.ID().String(), map[string]any{"role": "maintainer"}, admin)

	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	var body person
	mustDecode(t, changed.Body.Bytes(), &body)
	assert.Equal(t, "maintainer", body.Role)
	assert.Equal(t, viewerEmail, body.Email)
	current := fixture.mounted(t, http.MethodGet, "/me", nil, asViewer)
	require.Equal(t, http.StatusOK, current.Code)
	var self struct {
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
	}
	mustDecode(t, current.Body.Bytes(), &self)
	assert.Equal(t, "maintainer", self.Role)
	assert.Contains(t, self.Permissions, "submit_results")
	assert.NotContains(t, self.Permissions, "manage_people")
	assert.NotEqual(t, http.StatusForbidden, fixture.mounted(t, http.MethodPost, "/projects/x/pleadings", map[string]any{}, asViewer).Code, "what the new role may do is allowed at once")
}

func TestMeSaysWhatTheRoleMayDoAtLogin(t *testing.T) {
	fixture := newTestFixture(t)

	res := fixture.mounted(t, http.MethodPost, "/sessions", map[string]string{"email": adminEmail, "password": adminPassword}, func(*http.Request) {})

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var self struct {
		Permissions []string `json:"permissions"`
	}
	mustDecode(t, res.Body.Bytes(), &self)
	assert.Equal(t, uservo.RoleAdmin.Permissions().Strings(), self.Permissions)
}

func TestDeactivatingAPersonEndsTheirSessionAndTokensAndActivatingGivesBackOnlyTheTokens(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	token := fixture.issueToken(t, viewer, "read")
	asViewer := func(req *http.Request) { req.AddCookie(viewer) }
	asToken := func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+token) }
	path := "/admin/users/" + fixture.viewer.ID().String()
	require.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodGet, "/me", nil, asViewer).Code)
	require.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodGet, "/me", nil, asToken).Code)

	off := fixture.mounted(t, http.MethodPatch, path, map[string]any{"is_active": false}, admin)

	require.Equal(t, http.StatusOK, off.Code, off.Body.String())
	var body person
	mustDecode(t, off.Body.Bytes(), &body)
	assert.False(t, body.IsActive)
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodGet, "/me", nil, asViewer).Code)
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodGet, "/me", nil, asToken).Code)
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodPost, "/sessions", map[string]string{"email": viewerEmail, "password": viewerPassword}, func(*http.Request) {}).Code)

	fixture.clock.advance(time.Hour)
	on := fixture.mounted(t, http.MethodPatch, path, map[string]any{"is_active": true}, admin)

	require.Equal(t, http.StatusOK, on.Code, on.Body.String())
	mustDecode(t, on.Body.Bytes(), &body)
	assert.True(t, body.IsActive)
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodGet, "/me", nil, asViewer).Code, "the session they had is not given back")
	assert.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodGet, "/me", nil, asToken).Code, "the token is")
	assert.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodPost, "/sessions", map[string]string{"email": viewerEmail, "password": viewerPassword}, func(*http.Request) {}).Code)
}

func TestTheLastAdministratorCannotBeDemotedOrDeactivatedAndTheAnswerIsTheTextOfTheDomain(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	path := "/admin/users/" + fixture.admin.ID().String()

	for name, change := range map[string]map[string]any{
		"demote":     {"role": "viewer"},
		"deactivate": {"is_active": false},
		"both":       {"role": "maintainer", "is_active": false},
	} {
		t.Run(name, func(t *testing.T) {
			res := fixture.mounted(t, http.MethodPatch, path, change, admin)

			assert.Equal(t, http.StatusConflict, res.Code, res.Body.String())
			assert.Equal(t, lastAdministrator, titleOf(t, res))
		})
	}
	assert.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodGet, "/me", nil, admin).Code, "nothing was changed")
}

func TestAnAdministratorMayStepDownWhenAnotherOneRemains(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	other := fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.viewer.ID().String(), map[string]any{"role": "admin"}, admin)
	require.Equal(t, http.StatusOK, other.Code, other.Body.String())

	res := fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.admin.ID().String(), map[string]any{"role": "viewer"}, admin)

	assert.Equal(t, http.StatusOK, res.Code, res.Body.String())
}

func TestTwoAdministratorsTakingEachOtherOutAtOnceLeaveOne(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	other := fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.viewer.ID().String(), map[string]any{"role": "admin"}, admin)
	require.Equal(t, http.StatusOK, other.Code, other.Body.String())
	viewerCookie := fixture.loginCookie(t, viewerEmail, viewerPassword)
	asOther := func(req *http.Request) { req.AddCookie(viewerCookie) }

	var codes [2]int
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		codes[0] = fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.viewer.ID().String(), map[string]any{"is_active": false}, admin).Code
	}()
	go func() {
		defer group.Done()
		codes[1] = fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.admin.ID().String(), map[string]any{"is_active": false}, asOther).Code
	}()
	group.Wait()

	assert.Contains(t, codes[:], http.StatusOK, "one of them is done")
	assert.NotEqual(t, [2]int{http.StatusOK, http.StatusOK}, codes, "never both: the other is refused by the rule or already out")
	active := 0
	for _, id := range []user.User{fixture.admin, fixture.viewer} {
		found, err := fixture.users.ByID(context.Background(), id.ID())
		require.NoError(t, err)
		if found.IsActive() {
			active++
		}
	}
	assert.Equal(t, 1, active, "one administrator remains")
}

func TestARefusedChangeSaysWhyAndLeavesThePersonAsTheyWere(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	stranger := fixture.otherOrganization(t)
	cases := []struct {
		name string
		path string
		body any
		code int
	}{
		{"nothing to change", "/admin/users/" + fixture.viewer.ID().String(), map[string]any{}, http.StatusBadRequest},
		{"a role that does not exist", "/admin/users/" + fixture.viewer.ID().String(), map[string]any{"role": "owner"}, http.StatusBadRequest},
		{"not an id", "/admin/users/nope", map[string]any{"role": "viewer"}, http.StatusBadRequest},
		{"nobody", "/admin/users/" + uuid.NewString(), map[string]any{"role": "viewer"}, http.StatusNotFound},
		{"somebody of another organization", "/admin/users/" + stranger.ID().String(), map[string]any{"is_active": false}, http.StatusNotFound},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			res := fixture.mounted(t, http.MethodPatch, tcase.path, tcase.body, admin)

			assert.Equal(t, tcase.code, res.Code, res.Body.String())
		})
	}
	kept, err := fixture.users.ByID(context.Background(), stranger.ID())
	require.NoError(t, err)
	assert.True(t, kept.IsActive(), "the person of another organization was not touched")
}

func TestAnAdministratorGivesATemporaryPasswordThatEndsTheSessionsAndMustBeChanged(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	asViewer := func(req *http.Request) { req.AddCookie(viewer) }
	path := "/admin/users/" + fixture.viewer.ID().String() + "/password"
	fixture.clock.advance(time.Minute)

	res := fixture.mounted(t, http.MethodPost, path, map[string]string{"password": "Temporary-pass-9"}, admin)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodGet, "/me", nil, asViewer).Code, "their sessions end")
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodPost, "/sessions", map[string]string{"email": viewerEmail, "password": viewerPassword}, func(*http.Request) {}).Code)
	login := fixture.mounted(t, http.MethodPost, "/sessions", map[string]string{"email": viewerEmail, "password": "Temporary-pass-9"}, func(*http.Request) {})
	require.Equal(t, http.StatusOK, login.Code, login.Body.String())
	var self struct {
		MustChangePassword bool `json:"must_change_password"`
	}
	mustDecode(t, login.Body.Bytes(), &self)
	assert.True(t, self.MustChangePassword)
}

func TestAnAdministratorCannotGiveThemselvesATemporaryPassword(t *testing.T) {
	fixture := newTestFixture(t)

	res := fixture.mounted(t, http.MethodPost, "/admin/users/"+fixture.admin.ID().String()+"/password", map[string]string{"password": "Temporary-pass-9"}, fixture.asAdmin(t))

	assert.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	assert.Equal(t, ownPasswordText, titleOf(t, res))
}

func TestARefusedTemporaryPasswordSaysWhy(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	stranger := fixture.otherOrganization(t)
	cases := []struct {
		name string
		path string
		body any
		code int
	}{
		{"too short", "/admin/users/" + fixture.viewer.ID().String() + "/password", map[string]string{"password": "short"}, http.StatusBadRequest},
		{"no password", "/admin/users/" + fixture.viewer.ID().String() + "/password", map[string]string{}, http.StatusBadRequest},
		{"nobody", "/admin/users/" + uuid.NewString() + "/password", map[string]string{"password": "Temporary-pass-9"}, http.StatusNotFound},
		{"somebody of another organization", "/admin/users/" + stranger.ID().String() + "/password", map[string]string{"password": "Temporary-pass-9"}, http.StatusNotFound},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			res := fixture.mounted(t, http.MethodPost, tcase.path, tcase.body, admin)

			assert.Equal(t, tcase.code, res.Code, res.Body.String())
		})
	}
	assert.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodPost, "/sessions", map[string]string{"email": viewerEmail, "password": viewerPassword}, func(*http.Request) {}).Code, "the password of the person is the one they had")
}

func TestAnAdministratorSeesAndRevokesTheTokensOfAPersonAndIsToldHowMany(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	first := fixture.issueToken(t, viewer, "read")
	fixture.issueToken(t, viewer, "read")
	path := "/admin/users/" + fixture.viewer.ID().String() + "/tokens"

	listed := fixture.mounted(t, http.MethodGet, path, nil, admin)

	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	var page struct {
		Items []struct {
			Name      string `json:"name"`
			IsRevoked bool   `json:"is_revoked"`
		} `json:"items"`
	}
	mustDecode(t, listed.Body.Bytes(), &page)
	assert.Len(t, page.Items, 2)

	revoked := fixture.mounted(t, http.MethodDelete, path, nil, admin)

	require.Equal(t, http.StatusOK, revoked.Code, revoked.Body.String())
	var counted struct {
		Revoked int `json:"revoked"`
	}
	mustDecode(t, revoked.Body.Bytes(), &counted)
	assert.Equal(t, 2, counted.Revoked)
	assert.Equal(t, http.StatusUnauthorized, fixture.mounted(t, http.MethodGet, "/me", nil, func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+first) }).Code)
	again := fixture.mounted(t, http.MethodDelete, path, nil, admin)
	mustDecode(t, again.Body.Bytes(), &counted)
	assert.Equal(t, 0, counted.Revoked, "there is nothing left to revoke")
	assert.Equal(t, http.StatusOK, fixture.mounted(t, http.MethodGet, "/me", nil, func(req *http.Request) { req.AddCookie(viewer) }).Code, "their session goes on")
}

func TestTheTokensOfSomebodyOfAnotherOrganizationAreNotSeenNorRevoked(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	stranger := fixture.otherOrganization(t)

	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		res := fixture.mounted(t, method, "/admin/users/"+stranger.ID().String()+"/tokens", nil, admin)

		assert.Equal(t, http.StatusNotFound, res.Code, method+" "+res.Body.String())
	}
}

func (f *testFixture) otherOrganization(t *testing.T) user.User {
	t.Helper()
	ctx := context.Background()
	slug, err := tenantvo.NewSlug("elsewhere")
	require.NoError(t, err)
	home, err := tenant.NewTenant(slug, organizationtest.TenantDisplayName(t, "Elsewhere"), testNow)
	require.NoError(t, err)
	home.ClearEvents()
	require.NoError(t, f.tenants.Save(ctx, home))
	made := seedUser(t, f.users, f.credentials, f.hasher, home, "stranger@elsewhere.test", "Stranger", uservo.RoleAdmin, "stranger-password!")
	return made
}

func TestAskingForWhatIsAlreadySoIsAnswerOkAndChangesNothing(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	path := "/admin/users/" + fixture.viewer.ID().String()
	before, err := fixture.users.ByID(context.Background(), fixture.viewer.ID())
	require.NoError(t, err)
	for range 2 {
		res := fixture.mounted(t, http.MethodPatch, path, map[string]any{"role": "viewer", "is_active": true}, admin)

		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	}
	stored, err := fixture.users.ByID(context.Background(), fixture.viewer.ID())
	require.NoError(t, err)
	assert.Equal(t, before.Version(), stored.Version())
	assert.Equal(t, before.ActiveSince(), stored.ActiveSince())

	first := fixture.mounted(t, http.MethodPatch, path, map[string]any{"is_active": false}, admin)
	second := fixture.mounted(t, http.MethodPatch, path, map[string]any{"is_active": false}, admin)

	assert.Equal(t, http.StatusOK, first.Code, first.Body.String())
	assert.Equal(t, http.StatusOK, second.Code, second.Body.String())
}

func TestARoleAndAStateAskedTogetherAreDoneTogetherOrNotAtAll(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	own := "/admin/users/" + fixture.admin.ID().String()

	refused := fixture.mounted(t, http.MethodPatch, own, map[string]any{"role": "viewer", "is_active": false}, admin)

	require.Equal(t, http.StatusConflict, refused.Code, refused.Body.String())
	assert.Equal(t, lastAdministrator, titleOf(t, refused))
	stored, err := fixture.users.ByID(context.Background(), fixture.admin.ID())
	require.NoError(t, err)
	assert.Equal(t, uservo.RoleAdmin, stored.Role())
	assert.True(t, stored.IsActive())

	other := fixture.mounted(t, http.MethodPatch, "/admin/users/"+fixture.viewer.ID().String(), map[string]any{"role": "admin"}, admin)
	require.Equal(t, http.StatusOK, other.Code, other.Body.String())
	both := fixture.mounted(t, http.MethodPatch, own, map[string]any{"role": "viewer", "is_active": false}, admin)
	require.Equal(t, http.StatusOK, both.Code, both.Body.String())
	var body person
	mustDecode(t, both.Body.Bytes(), &body)
	assert.Equal(t, "viewer", body.Role)
	assert.False(t, body.IsActive)
}

func TestActivatingAPersonWhoHasNoPasswordYetSaysWhatToDoAndTheListShowsThem(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.asAdmin(t)
	home, err := fixture.tenants.ByID(context.Background(), fixture.admin.TenantID())
	require.NoError(t, err)
	waiting, err := user.NewPendingUser(home.ID(), mustEmail(t, "waiting@example.com"), organizationtest.UserDisplayName(t, "Waiting"), uservo.RoleViewer, fixture.clock.Now())
	require.NoError(t, err)
	waiting.ClearEvents()
	require.NoError(t, fixture.users.Save(context.Background(), waiting))

	refused := fixture.mounted(t, http.MethodPatch, "/admin/users/"+waiting.ID().String(), map[string]any{"is_active": true}, admin)

	require.Equal(t, http.StatusConflict, refused.Code, refused.Body.String())
	assert.Contains(t, refused.Body.String(), "this person has no password yet: give them a temporary one, and they become active")
	listed := fixture.mounted(t, http.MethodGet, "/admin/users", nil, admin)
	require.Equal(t, http.StatusOK, listed.Code, listed.Body.String())
	var page struct {
		Items []struct {
			Email   string `json:"email"`
			Pending bool   `json:"pending"`
		} `json:"items"`
	}
	mustDecode(t, listed.Body.Bytes(), &page)
	pending := map[string]bool{}
	for _, item := range page.Items {
		pending[item.Email] = item.Pending
	}
	assert.True(t, pending["waiting@example.com"])
	assert.False(t, pending[adminEmail])
}
