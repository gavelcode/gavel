package v1integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
)

func TestListGavelspaces_Empty(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodGet, "/gavelspaces", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var body struct {
		Items      []any   `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Empty(t, body.Items)
	require.Nil(t, body.NextCursor)
}

func TestCreateGavelspace_AdminSuccess(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodPost, "/gavelspaces", map[string]string{"name": "acme"}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())

	var body struct {
		Name string `json:"name"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Equal(t, "acme", body.Name)
}

func TestCreateGavelspace_RequiresAdmin(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, viewerEmail, viewerPassword)

	res := fixture.do(t, http.MethodPost, "/gavelspaces", map[string]string{"name": "acme"}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestGetGavelspace_NotFound(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodGet, "/gavelspaces/missing", nil, cookie)
	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestGetGavelspace_Success(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	createRes := fixture.do(t, http.MethodPost, "/gavelspaces", map[string]string{"name": "acme"}, cookie)
	require.Equal(t, http.StatusCreated, createRes.Code)

	res := fixture.do(t, http.MethodGet, "/gavelspaces/acme", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var body struct {
		Name     string `json:"name"`
		Projects []any  `json:"projects"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Equal(t, "acme", body.Name)
	require.Empty(t, body.Projects)
}

func createGavelspaceViaAPI(t *testing.T, fixture *testFixture, cookie *http.Cookie, name string) {
	t.Helper()
	res := fixture.do(t, http.MethodPost, "/gavelspaces", map[string]string{"name": name}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
}

func projectIDsOfGavelspace(t *testing.T, fixture *testFixture, cookie *http.Cookie, name string) []string {
	t.Helper()
	res := fixture.do(t, http.MethodGet, "/gavelspaces/"+name, nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var detail struct {
		Projects []struct {
			ID string `json:"id"`
		} `json:"projects"`
	}
	mustDecode(t, res.Body.Bytes(), &detail)
	ids := make([]string, 0, len(detail.Projects))
	for _, project := range detail.Projects {
		ids = append(ids, project.ID)
	}
	return ids
}

func problemTitleOf(t *testing.T, res *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Title string `json:"title"`
	}
	mustDecode(t, res.Body.Bytes(), &problem)
	return problem.Title
}

func TestCreateGavelspace_ThatExistsIsAConflictAndKeepsItsProjects(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")
	projectID := seedProject(fixture, "core", "Core")
	reg := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": projectID}, cookie)
	require.Equal(t, http.StatusNoContent, reg.Code, reg.Body.String())

	res := fixture.do(t, http.MethodPost, "/gavelspaces", map[string]string{"name": "acme"}, cookie)

	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	require.Equal(t, "a gavelspace with that name already exists", problemTitleOf(t, res))
	require.Equal(t, []string{projectID}, projectIDsOfGavelspace(t, fixture, cookie, "acme"))
}

func TestCreateGavelspace_NamesThatCannotBeShownAreRefused(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	for _, name := range []string{"..", "two\nlines", strings.Repeat("a", 101)} {
		res := fixture.do(t, http.MethodPost, "/gavelspaces", map[string]string{"name": name}, cookie)
		require.Equal(t, http.StatusBadRequest, res.Code, "%q: %s", name, res.Body.String())
	}
}

func TestRegisterGavelspaceProject_Success(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")
	projectID := seedProject(fixture, "core", "Core")

	res := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": projectID}, cookie)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())
	require.Equal(t, []string{projectID}, projectIDsOfGavelspace(t, fixture, cookie, "acme"))
}

func TestRegisterGavelspaceProject_TwelveAtOnceAllStay(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")
	ids := make([]string, 0, 12)
	for index := range 12 {
		ids = append(ids, seedProject(fixture, fmt.Sprintf("p%d", index), "P"))
	}

	codes := make([]int, len(ids))
	var group sync.WaitGroup
	for index, id := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			res := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": id}, cookie)
			codes[index] = res.Code
		}()
	}
	group.Wait()

	for _, code := range codes {
		require.Equal(t, http.StatusNoContent, code)
	}
	require.ElementsMatch(t, ids, projectIDsOfGavelspace(t, fixture, cookie, "acme"))
}

func TestRegisterGavelspaceProject_ThatIsAlreadyThereIsAConflict(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")
	projectID := seedProject(fixture, "core", "Core")
	body := map[string]any{"project_id": projectID}
	require.Equal(t, http.StatusNoContent, fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", body, cookie).Code)

	res := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", body, cookie)

	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	require.Equal(t, "project is already in the gavelspace", problemTitleOf(t, res))
}

func TestRegisterGavelspaceProject_ThatDoesNotExistInTheOrganizationIsNotFoundWithItsOwnText(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")

	res := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": uuid.NewString()}, cookie)

	require.Equal(t, http.StatusNotFound, res.Code, res.Body.String())
	require.Equal(t, "the project does not exist in this organization", problemTitleOf(t, res))
	require.Empty(t, projectIDsOfGavelspace(t, fixture, cookie, "acme"))
}

func TestRegisterGavelspaceProject_RequiresAdmin(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, viewerEmail, viewerPassword)

	res := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": uuid.NewString()}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestRegisterGavelspaceProject_GavelspaceNotFound(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	projectID := seedProject(fixture, "core", "Core")

	res := fixture.do(t, http.MethodPost, "/gavelspaces/missing/projects", map[string]any{"project_id": projectID}, cookie)

	require.Equal(t, http.StatusNotFound, res.Code)
	require.Equal(t, "gavelspace not found", problemTitleOf(t, res))
}

func TestRemoveGavelspaceProject_Success(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")
	projectID := seedProject(fixture, "core", "Core")
	reg := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": projectID}, cookie)
	require.Equal(t, http.StatusNoContent, reg.Code)

	del := fixture.do(t, http.MethodDelete, "/gavelspaces/acme/projects/"+projectID, nil, cookie)

	require.Equal(t, http.StatusNoContent, del.Code, del.Body.String())
	require.Empty(t, projectIDsOfGavelspace(t, fixture, cookie, "acme"))
	require.Equal(t, http.StatusOK, fixture.do(t, http.MethodGet, "/projects/core", nil, cookie).Code)
}

func TestDeleteGavelspace_RemovesOnlyTheGavelspace(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createGavelspaceViaAPI(t, fixture, cookie, "acme")
	projectID := seedProject(fixture, "core", "Core")
	reg := fixture.do(t, http.MethodPost, "/gavelspaces/acme/projects", map[string]any{"project_id": projectID}, cookie)
	require.Equal(t, http.StatusNoContent, reg.Code)

	res := fixture.do(t, http.MethodDelete, "/gavelspaces/acme", nil, cookie)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())
	require.Equal(t, http.StatusNotFound, fixture.do(t, http.MethodGet, "/gavelspaces/acme", nil, cookie).Code)
	require.Equal(t, http.StatusOK, fixture.do(t, http.MethodGet, "/projects/core", nil, cookie).Code)
}

func TestDeleteGavelspace_ThatDoesNotExistIsNotFound(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodDelete, "/gavelspaces/missing", nil, cookie)

	require.Equal(t, http.StatusNotFound, res.Code)
	require.Equal(t, "gavelspace not found", problemTitleOf(t, res))
}

func TestDeclareGavelspace_CreatesItAndAddsWhatIsMissing(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	coreID := seedProject(fixture, "core", "Core")
	seedProject(fixture, "cli", "CLI")

	first := fixture.do(t, http.MethodPost, "/gavelspaces/mono/declaration", map[string]any{"project_keys": []string{"core"}}, cookie)
	second := fixture.do(t, http.MethodPost, "/gavelspaces/mono/declaration", map[string]any{"project_keys": []string{"core", "cli"}}, cookie)

	var firstBody, secondBody struct {
		Created bool     `json:"created"`
		Added   []string `json:"added"`
	}
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	mustDecode(t, first.Body.Bytes(), &firstBody)
	mustDecode(t, second.Body.Bytes(), &secondBody)
	require.True(t, firstBody.Created)
	require.Equal(t, []string{"core"}, firstBody.Added)
	require.False(t, secondBody.Created)
	require.Equal(t, []string{"cli"}, secondBody.Added)
	require.Contains(t, projectIDsOfGavelspace(t, fixture, cookie, "mono"), coreID)
	require.Len(t, projectIDsOfGavelspace(t, fixture, cookie, "mono"), 2)
}

func TestDeclareGavelspace_SeveralAtOnceCreateItOnceAndKeepEverything(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	keys := make([]string, 0, 12)
	for index := range 12 {
		key := fmt.Sprintf("p%d", index)
		keys = append(keys, key)
		seedProject(fixture, key, "P")
	}

	created := make([]bool, len(keys))
	var group sync.WaitGroup
	for index, key := range keys {
		group.Add(1)
		go func() {
			defer group.Done()
			res := fixture.do(t, http.MethodPost, "/gavelspaces/mono/declaration", map[string]any{"project_keys": []string{key}}, cookie)
			var body struct {
				Created bool `json:"created"`
			}
			if res.Code == http.StatusOK {
				mustDecode(t, res.Body.Bytes(), &body)
			}
			created[index] = body.Created
		}()
	}
	group.Wait()

	creations := 0
	for _, wasCreated := range created {
		if wasCreated {
			creations++
		}
	}
	require.Equal(t, 1, creations)
	require.Len(t, projectIDsOfGavelspace(t, fixture, cookie, "mono"), 12)
}

func TestDeclareGavelspace_ProjectOfNobodyIsNotFoundAndCreatesNothing(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodPost, "/gavelspaces/mono/declaration", map[string]any{"project_keys": []string{"ghost"}}, cookie)

	require.Equal(t, http.StatusNotFound, res.Code, res.Body.String())
	require.Equal(t, "these projects do not exist in this organization: ghost", problemTitleOf(t, res))
	require.Equal(t, http.StatusNotFound, fixture.do(t, http.MethodGet, "/gavelspaces/mono", nil, cookie).Code)
}

func TestDeclareGavelspace_WithoutKeysIsABadRequest(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodPost, "/gavelspaces/mono/declaration", map[string]any{"project_keys": []string{}}, cookie)

	require.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
}

func (f *testFixture) throughRouter(t *testing.T, method, rawPath string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	payload := []byte(nil)
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		require.NoError(t, err)
	}
	req := httptest.NewRequestWithContext(context.Background(), method, "/api/v1"+rawPath, bytes.NewReader(payload))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func TestAGavelspaceIsFoundAndDeletedByItsOwnNameWhateverCharactersItHas(t *testing.T) {
	names := []string{"100% Rust", "a%41", "a/b", "café ñandú", "plain", "x%2Fy", "100%", "a b+c", "q?r#s"}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			fixture := newTestFixture(t)
			cookie := fixture.loginCookie(t, adminEmail, adminPassword)
			for _, other := range []string{"aA", "a/b", "100", "x/y", "aa"} {
				if other != name {
					created := fixture.throughRouter(t, http.MethodPost, "/gavelspaces", map[string]string{"name": other}, cookie)
					require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
				}
			}
			created := fixture.throughRouter(t, http.MethodPost, "/gavelspaces", map[string]string{"name": name}, cookie)
			require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
			escaped := "/gavelspaces/" + url.PathEscape(name)

			found := fixture.throughRouter(t, http.MethodGet, escaped, nil, cookie)
			require.Equal(t, http.StatusOK, found.Code, found.Body.String())
			var body struct {
				Name string `json:"name"`
			}
			mustDecode(t, found.Body.Bytes(), &body)
			assert.Equal(t, name, body.Name)

			deleted := fixture.throughRouter(t, http.MethodDelete, escaped, nil, cookie)
			require.Equal(t, http.StatusNoContent, deleted.Code, deleted.Body.String())
			gone := fixture.throughRouter(t, http.MethodGet, escaped, nil, cookie)
			assert.Equal(t, http.StatusNotFound, gone.Code)
			listed := fixture.throughRouter(t, http.MethodGet, "/gavelspaces", nil, cookie)
			var page struct {
				Items []struct {
					Name string `json:"name"`
				} `json:"items"`
			}
			mustDecode(t, listed.Body.Bytes(), &page)
			for _, item := range page.Items {
				assert.NotEqual(t, name, item.Name)
			}
		})
	}
}

func TestDeletingANameThatLooksEncodedDeletesOnlyThatName(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	for _, name := range []string{"a%41", "aA"} {
		created := fixture.throughRouter(t, http.MethodPost, "/gavelspaces", map[string]string{"name": name}, cookie)
		require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	}

	deleted := fixture.throughRouter(t, http.MethodDelete, "/gavelspaces/"+url.PathEscape("a%41"), nil, cookie)

	require.Equal(t, http.StatusNoContent, deleted.Code, deleted.Body.String())
	assert.Equal(t, http.StatusOK, fixture.throughRouter(t, http.MethodGet, "/gavelspaces/aA", nil, cookie).Code)
	assert.Equal(t, http.StatusNotFound, fixture.throughRouter(t, http.MethodGet, "/gavelspaces/"+url.PathEscape("a%41"), nil, cookie).Code)
}

func TestAProjectIsFoundByItsKeyWhateverCharactersItHas(t *testing.T) {
	for _, key := range []string{"core", "a%41", "100% Rust", "café"} {
		t.Run(key, func(t *testing.T) {
			fixture := newTestFixture(t)
			cookie := fixture.loginCookie(t, adminEmail, adminPassword)
			seedProject(fixture, key, "Some project")

			found := fixture.throughRouter(t, http.MethodGet, "/projects/"+url.PathEscape(key), nil, cookie)

			require.Equal(t, http.StatusOK, found.Code, found.Body.String())
			var body struct {
				Key string `json:"key"`
			}
			mustDecode(t, found.Body.Bytes(), &body)
			assert.Equal(t, key, body.Key)
		})
	}
}

func TestAGavelspaceIsDeclaredUnderItsOwnNameWhateverCharactersItHas(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	seedProject(fixture, "core", "Core")

	declared := fixture.throughRouter(t, http.MethodPost, "/gavelspaces/"+url.PathEscape("100% Rust")+"/declaration", map[string]any{"project_keys": []string{"core"}}, cookie)

	require.Equal(t, http.StatusOK, declared.Code, declared.Body.String())
	found := fixture.throughRouter(t, http.MethodGet, "/gavelspaces/"+url.PathEscape("100% Rust"), nil, cookie)
	require.Equal(t, http.StatusOK, found.Code, found.Body.String())
}

func (f *testFixture) knownAsProject(t *testing.T, id, key string) {
	t.Helper()
	f.projects.put(&projectgetbykey.ProjectDetail{
		ID: id, Key: key, Name: key, DefaultBranch: "main",
		CreatedAt:        time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC),
		TargetPattern:    "//...",
		Languages:        []string{"go"},
		QualityGateRules: []projectgetbykey.QualityGateRuleView{},
	})
}

func declared(t *testing.T, fixture *testFixture, cookie *http.Cookie, gavelspace string, keys ...string) int {
	t.Helper()
	res := fixture.throughRouter(t, http.MethodPost, "/gavelspaces/"+url.PathEscape(gavelspace)+"/declaration", map[string]any{"project_keys": keys}, cookie)
	return res.Code
}

func TestAProjectCannotBeDeclaredInASecondGavelspaceAndTheRefusalNamesTheFirst(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	seedProject(fixture, "backend", "Backend")
	require.Equal(t, http.StatusOK, declared(t, fixture, cookie, "shop", "backend"))

	res := fixture.throughRouter(t, http.MethodPost, "/gavelspaces/store/declaration", map[string]any{"project_keys": []string{"backend"}}, cookie)

	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), "project backend belongs to the gavelspace shop")
	assert.Equal(t, http.StatusNotFound, fixture.throughRouter(t, http.MethodGet, "/gavelspaces/store", nil, cookie).Code)
}

func TestAProjectRegisteredByHandInASecondGavelspaceIsRefused(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	projectID := seedProject(fixture, "backend", "Backend")
	require.Equal(t, http.StatusOK, declared(t, fixture, cookie, "shop", "backend"))
	require.Equal(t, http.StatusCreated, fixture.throughRouter(t, http.MethodPost, "/gavelspaces", map[string]string{"name": "store"}, cookie).Code)

	res := fixture.throughRouter(t, http.MethodPost, "/gavelspaces/store/projects", map[string]string{"project_id": projectID}, cookie)

	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	assert.Contains(t, res.Body.String(), "belongs to the gavelspace shop")
}

func TestAProjectTakenOutOfItsGavelspaceCanJoinAnother(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	projectID := seedProject(fixture, "backend", "Backend")
	require.Equal(t, http.StatusOK, declared(t, fixture, cookie, "shop", "backend"))
	removed := fixture.throughRouter(t, http.MethodDelete, "/gavelspaces/shop/projects/"+projectID, nil, cookie)
	require.Equal(t, http.StatusNoContent, removed.Code, removed.Body.String())

	assert.Equal(t, http.StatusOK, declared(t, fixture, cookie, "store", "backend"))
}

func TestTwoGavelspacesDeclaringTheSameProjectAtOnceLeaveOneOwner(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	seedProject(fixture, "backend", "Backend")
	names := []string{"one", "two", "three", "four", "five", "six"}
	codes := make(chan int, len(names))
	var group sync.WaitGroup
	for _, name := range names {
		group.Add(1)
		go func() {
			defer group.Done()
			codes <- declared(t, fixture, cookie, name, "backend")
		}()
	}
	group.Wait()
	close(codes)

	won, refused := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			won++
		case http.StatusConflict:
			refused++
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	assert.Equal(t, 1, won)
	assert.Equal(t, len(names)-1, refused)
}

func TestARunThatNamesAnotherGavelspaceIsRefusedBeforeAnythingIsStored(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	project := seedProjectInRepo(t, fixture)
	fixture.knownAsProject(t, project.ID().String(), "ingest-test")
	require.Equal(t, http.StatusOK, declared(t, fixture, cookie, "shop", "ingest-test"))

	refused := fixture.throughRouter(t, http.MethodPost, "/casefiles", map[string]any{
		"project_id": project.ID().String(), "commit_sha": "abc123", "branch": "main", "gavelspace": "store",
	}, cookie)
	require.Equal(t, http.StatusConflict, refused.Code, refused.Body.String())
	assert.Contains(t, refused.Body.String(), "belongs to the gavelspace shop")
	assert.Contains(t, refused.Body.String(), "rename it in gavel.yaml")

	for name, gavelspace := range map[string]any{"its own": "shop", "an older CLI": nil} {
		body := map[string]any{"project_id": project.ID().String(), "commit_sha": "abc123", "branch": "main"}
		if gavelspace != nil {
			body["gavelspace"] = gavelspace
		}
		accepted := fixture.throughRouter(t, http.MethodPost, "/casefiles", body, cookie)
		assert.Equal(t, http.StatusCreated, accepted.Code, "%s: %s", name, accepted.Body.String())
	}
}

func TestTheBaselineOfAProjectOfAnotherGavelspaceIsRefused(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	project := seedProjectInRepo(t, fixture)
	fixture.knownAsProject(t, project.ID().String(), "ingest-test")
	require.Equal(t, http.StatusOK, declared(t, fixture, cookie, "shop", "ingest-test"))

	refused := fixture.throughRouter(t, http.MethodGet, "/projects/ingest-test/baseline?gavelspace=store", nil, cookie)
	assert.Equal(t, http.StatusConflict, refused.Code, refused.Body.String())

	assert.Equal(t, http.StatusOK, fixture.throughRouter(t, http.MethodGet, "/projects/ingest-test/baseline?gavelspace=shop", nil, cookie).Code)
	assert.Equal(t, http.StatusOK, fixture.throughRouter(t, http.MethodGet, "/projects/ingest-test/baseline", nil, cookie).Code)
}
