package v1integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func seedProject(f *testFixture, key, name string) string {
	projectID := uuid.NewString()
	f.projects.put(&projectgetbykey.ProjectDetail{
		ID:               projectID,
		Key:              key,
		Name:             name,
		DefaultBranch:    "main",
		CreatedAt:        time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC),
		TargetPattern:    "//...",
		Languages:        []string{"go"},
		QualityGateRules: []projectgetbykey.QualityGateRuleView{},
	})
	return projectID
}

func TestListProjects_Empty(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/projects", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items []any `json:"items"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Empty(t, body.Items)
}

func TestGetProject_Success(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	projectID := seedProject(f, "core", "Core")

	res := f.do(t, http.MethodGet, "/projects/core", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		ID  string `json:"id"`
		Key string `json:"key"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Equal(t, projectID, body.ID)
	require.Equal(t, "core", body.Key)
}

func TestGetProject_NotFound(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	res := f.do(t, http.MethodGet, "/projects/missing", nil, cookie)
	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestCreateProject_RequiresAdmin(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, viewerEmail, viewerPassword)
	res := f.do(t, http.MethodPost, "/projects", map[string]string{
		"key": "x", "name": "X", "target_pattern": "//x/...",
	}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestCreateProject_AdminSuccess(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	res := f.do(t, http.MethodPost, "/projects", map[string]string{
		"key": "newproj", "name": "New", "target_pattern": "//new/...",
	}, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	var body struct {
		ProjectID string `json:"project_id"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.NotEmpty(t, body.ProjectID)
}

func TestUpdateProjectQualityGate_RequiresAdmin(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, viewerEmail, viewerPassword)
	res := f.do(t, http.MethodPut, "/projects/core/quality-gate", map[string]any{"rules": []any{}}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestUpdateProjectLanguages_RequiresAdmin(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, viewerEmail, viewerPassword)
	res := f.do(t, http.MethodPut, "/projects/core/languages", map[string]any{"languages": []string{"go"}}, cookie)
	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestListProjectCaseFiles_Empty(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	seedProject(f, "core", "Core")

	res := f.do(t, http.MethodGet, "/projects/core/casefiles", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items []any `json:"items"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Empty(t, body.Items)
}

func TestListProjectPleadings_Empty(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	seedProject(f, "core", "Core")

	res := f.do(t, http.MethodGet, "/projects/core/pleadings", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
}

func TestFileProjectPleading_RequiresAdminSessionOrIngestToken(t *testing.T) {
	fixture := newTestFixture(t)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	viewerSession := fixture.call(http.MethodPost, "/projects/core/pleadings", func(req *http.Request) { req.AddCookie(viewer) })
	require.Equal(t, http.StatusForbidden, viewerSession.Code)

	withToken := func(secret string) credential {
		return func(req *http.Request) { req.Header.Set("Authorization", "Bearer "+secret) }
	}

	readOnly := fixture.call(http.MethodPost, "/projects/core/pleadings", withToken(fixture.issueToken(t, cookie, "read")))
	require.Equal(t, http.StatusForbidden, readOnly.Code)

	ingest := fixture.call(http.MethodPost, "/projects/core/pleadings", withToken(fixture.issueToken(t, cookie, "ingest")))
	require.NotEqual(t, http.StatusForbidden, ingest.Code)
}

func TestGetProjectBaseline_Success(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	createRes := fixture.do(t, http.MethodPost, "/projects", map[string]string{
		"key": "core", "name": "Core", "target_pattern": "//core/...",
	}, cookie)
	require.Equal(t, http.StatusCreated, createRes.Code, createRes.Body.String())
	var created struct {
		ProjectID string `json:"project_id"`
	}
	mustDecode(t, createRes.Body.Bytes(), &created)

	tenantID, err := tenant.ParseTenantID(fixture.defTenantID)
	require.NoError(t, err)
	p, err := fixture.projRepo.FindByKey(context.Background(), tenantID, projecttest.Key(t, "core"))
	require.NoError(t, err)
	casefiletest.SeedBaseline(t, fixture.baselines, tenantID, p.ID(), "main", casefiletest.Standing([]string{"fp1"}, []string{"a1"}))

	fixture.projects.put(&projectgetbykey.ProjectDetail{
		ID: created.ProjectID, Key: "core", Name: "Core", DefaultBranch: "main",
		TargetPattern: "//core/...", Languages: []string{"go"},
		QualityGateRules: []projectgetbykey.QualityGateRuleView{},
	})

	res := fixture.do(t, http.MethodGet, "/projects/core/baseline", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Fingerprints []string `json:"fingerprints"`
		HasPrevious  bool     `json:"has_previous"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Equal(t, []string{"fp1"}, body.Fingerprints)
	require.True(t, body.HasPrevious)
}

func createProjectViaAPI(t *testing.T, fixture *testFixture, cookie *http.Cookie, extra map[string]any) {
	t.Helper()
	body := map[string]any{"key": "core", "name": "Core", "target_pattern": "//core/..."}
	for key, value := range extra {
		body[key] = value
	}
	res := fixture.do(t, http.MethodPost, "/projects", body, cookie)
	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	var created struct {
		ProjectID string `json:"project_id"`
	}
	mustDecode(t, res.Body.Bytes(), &created)
	fixture.projects.put(&projectgetbykey.ProjectDetail{
		ID: created.ProjectID, Key: "core", Name: "Core", DefaultBranch: "main",
		TargetPattern: "//core/...", Languages: []string{"go"},
		QualityGateRules: []projectgetbykey.QualityGateRuleView{},
	})
}

func storedProject(t *testing.T, fixture *testFixture) projectagg.Project {
	t.Helper()
	tenantID, err := tenant.ParseTenantID(fixture.defTenantID)
	require.NoError(t, err)
	stored, err := fixture.projRepo.FindByKey(context.Background(), tenantID, projecttest.Key(t, "core"))
	require.NoError(t, err)
	return stored
}

func zeroToleranceGateBody() map[string]any {
	return map[string]any{"rules": []map[string]any{
		{"subtype": "code_quality", "strategy": map[string]any{"type": "zero_tolerance"}},
	}}
}

func TestAdoptProjectQualityGate_SetsTheFirstGateWithProjectSyncToken(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	token := fixture.issueToken(t, cookie, "project_sync")

	res := fixture.doBearer(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), token)

	require.Equal(t, http.StatusCreated, res.Code, res.Body.String())
	require.Len(t, storedProject(t, fixture).GatePolicy().Rules(), 1)
}

func TestAdoptProjectQualityGate_ConflictsWhenTheProjectHasRules(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	token := fixture.issueToken(t, cookie, "project_sync")
	first := fixture.doBearer(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), token)
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())
	other := map[string]any{"rules": []map[string]any{
		{"subtype": "sast", "strategy": map[string]any{"type": "zero_tolerance"}},
	}}

	res := fixture.doBearer(t, http.MethodPost, "/projects/core/quality-gate", other, token)

	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	rules := storedProject(t, fixture).GatePolicy().Rules()
	require.Len(t, rules, 1)
	require.Equal(t, "code_quality", rules[0].Subtype())
}

func TestAdoptProjectQualityGate_RejectsAnInvalidGateAndAnUnknownProject(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	invalid := map[string]any{"rules": []map[string]any{
		{"subtype": "coverage", "strategy": map[string]any{"type": "min_percentage"}},
	}}

	bad := fixture.do(t, http.MethodPost, "/projects/core/quality-gate", invalid, cookie)
	missing := fixture.do(t, http.MethodPost, "/projects/missing/quality-gate", zeroToleranceGateBody(), cookie)

	require.Equal(t, http.StatusBadRequest, bad.Code, bad.Body.String())
	require.Equal(t, http.StatusNotFound, missing.Code, missing.Body.String())
}

func TestAdoptProjectQualityGate_WithoutRulesSaysAnInitialGateNeedsOne(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)

	adopting := fixture.do(t, http.MethodPost, "/projects/core/quality-gate", map[string]any{}, cookie)
	replacing := fixture.do(t, http.MethodPut, "/projects/core/quality-gate", map[string]any{}, cookie)

	require.Equal(t, http.StatusBadRequest, adopting.Code, adopting.Body.String())
	require.Contains(t, adopting.Body.String(), "an initial gate needs at least one rule")
	require.NotContains(t, adopting.Body.String(), "send []")
	require.Equal(t, http.StatusBadRequest, replacing.Code, replacing.Body.String())
	require.Contains(t, replacing.Body.String(), "send [] to remove the gate")
}

func TestAdoptProjectQualityGate_NeedsAuthenticationAndTheProjectSyncScopeOrAdminRole(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.loginCookie(t, adminEmail, adminPassword)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	createProjectViaAPI(t, fixture, admin, nil)
	ingestOnly := fixture.issueToken(t, admin, "ingest")

	anonymous := fixture.do(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), nil)
	asViewer := fixture.do(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), viewer)
	withIngest := fixture.doBearer(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), ingestOnly)

	require.Equal(t, http.StatusUnauthorized, anonymous.Code)
	require.Equal(t, http.StatusForbidden, asViewer.Code)
	require.Equal(t, http.StatusForbidden, withIngest.Code)
	require.Empty(t, storedProject(t, fixture).GatePolicy().Rules())
}

func TestReplaceProjectQualityGate_StaysAdminOnly(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.loginCookie(t, adminEmail, adminPassword)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	createProjectViaAPI(t, fixture, admin, nil)

	asViewer := fixture.do(t, http.MethodPut, "/projects/core/quality-gate", zeroToleranceGateBody(), viewer)
	asAdmin := fixture.do(t, http.MethodPut, "/projects/core/quality-gate", zeroToleranceGateBody(), admin)

	require.Equal(t, http.StatusForbidden, asViewer.Code)
	require.Equal(t, http.StatusNoContent, asAdmin.Code, asAdmin.Body.String())
}

func TestCreateProject_StoresTheRequestedDefaultBranch(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	createProjectViaAPI(t, fixture, cookie, map[string]any{"default_branch": "master"})

	require.Equal(t, "master", storedProject(t, fixture).DefaultBranch().String())
}

func TestCreateProject_RejectsAnInvalidDefaultBranch(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	res := fixture.do(t, http.MethodPost, "/projects", map[string]any{
		"key": "core", "name": "Core", "default_branch": "bad..name",
	}, cookie)

	require.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
}

func TestUpdateProjectDefaultBranch_AdminChangesIt(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)

	res := fixture.do(t, http.MethodPut, "/projects/core/default-branch", map[string]string{"default_branch": "master"}, cookie)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())
	require.Equal(t, "master", storedProject(t, fixture).DefaultBranch().String())
}

func TestUpdateProjectDefaultBranch_RejectsAnInvalidBranch(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)

	res := fixture.do(t, http.MethodPut, "/projects/core/default-branch", map[string]string{"default_branch": "bad..name"}, cookie)

	require.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
	require.Equal(t, "main", storedProject(t, fixture).DefaultBranch().String())
}

func TestUpdateProjectDefaultBranch_IsRefusedToAProjectSyncToken(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	syncToken := fixture.issueToken(t, cookie, "ingest", "project_sync")

	res := fixture.doBearer(t, http.MethodPut, "/projects/core/default-branch", map[string]string{"default_branch": "attacker"}, syncToken)

	require.Equal(t, http.StatusForbidden, res.Code, res.Body.String())
	require.Equal(t, "main", storedProject(t, fixture).DefaultBranch().String())
}

func TestUpdateProjectDefaultBranch_IsRefusedToAViewer(t *testing.T) {
	fixture := newTestFixture(t)
	admin := fixture.loginCookie(t, adminEmail, adminPassword)
	viewer := fixture.loginCookie(t, viewerEmail, viewerPassword)
	createProjectViaAPI(t, fixture, admin, nil)

	res := fixture.do(t, http.MethodPut, "/projects/core/default-branch", map[string]string{"default_branch": "master"}, viewer)

	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestUpdateProjectDefaultBranch_AcceptsATokenWithTheAdminScope(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	adminToken := fixture.issueToken(t, cookie, "admin")

	res := fixture.doBearer(t, http.MethodPut, "/projects/core/default-branch", map[string]string{"default_branch": "master"}, adminToken)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())
}

func TestAdoptProjectQualityGate_ConflictsWhenAnAdministratorEmptiedTheGate(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	token := fixture.issueToken(t, cookie, "project_sync")
	require.Equal(t, http.StatusCreated, fixture.doBearer(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), token).Code)
	require.Equal(t, http.StatusNoContent, fixture.do(t, http.MethodPut, "/projects/core/quality-gate", map[string]any{"rules": []any{}}, cookie).Code)

	res := fixture.doBearer(t, http.MethodPost, "/projects/core/quality-gate", zeroToleranceGateBody(), token)

	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())
	stored := storedProject(t, fixture)
	require.Empty(t, stored.GatePolicy().Rules())
	require.True(t, stored.GateDecided())
}

func TestReplaceProjectQualityGate_RefusesABodyThatIsNotAGateAndKeepsTheGate(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	require.Equal(t, http.StatusNoContent, fixture.do(t, http.MethodPut, "/projects/core/quality-gate", zeroToleranceGateBody(), cookie).Code)
	bodies := map[string]string{
		"the name that GET uses":  `{"quality_gate_rules":[{"subtype":"code_quality","strategy":{"type":"zero_tolerance"}}]}`,
		"rules null":              `{"rules":null}`,
		"an empty object":         `{}`,
		"min_percentage empty":    `{"rules":[{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{}}}]}`,
		"min_percentage null min": `{"rules":[{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{"min":null}}}]}`,
		"parameters of another":   `{"rules":[{"subtype":"code_quality","strategy":{"type":"zero_tolerance","max_violations":{"max":1}}}]}`,
		"a count that is partial": `{"rules":[{"subtype":"code_quality","strategy":{"type":"count_by_severity","count_by_severity":{"max_error":0}}}]}`,
	}

	for name, raw := range bodies {
		res := fixture.do(t, http.MethodPut, "/projects/core/quality-gate", json.RawMessage(raw), cookie)

		require.Equal(t, http.StatusBadRequest, res.Code, "%s: %s", name, res.Body.String())
		rules := storedProject(t, fixture).GatePolicy().Rules()
		require.Len(t, rules, 1, "%s must leave the gate as it was", name)
	}
}

func TestReplaceProjectQualityGate_KeepsAMinimumOfZeroThatWasSent(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)

	res := fixture.do(t, http.MethodPut, "/projects/core/quality-gate", json.RawMessage(`{"rules":[{"subtype":"coverage","strategy":{"type":"min_percentage","min_percentage":{"min":0}}}]}`), cookie)

	require.Equal(t, http.StatusNoContent, res.Code, res.Body.String())
	require.Equal(t, map[string]float64{"min": 0}, storedProject(t, fixture).GatePolicy().Rules()[0].Thresholds())
}

func TestUpdateProjectLanguages_RefusesABodyWithoutTheListAndKeepsTheLanguages(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	createProjectViaAPI(t, fixture, cookie, nil)
	require.Equal(t, http.StatusNoContent, fixture.do(t, http.MethodPut, "/projects/core/languages", map[string]any{"languages": []string{"go"}}, cookie).Code)

	res := fixture.do(t, http.MethodPut, "/projects/core/languages", json.RawMessage(`{}`), cookie)

	require.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
	require.Len(t, storedProject(t, fixture).Languages(), 1)
}
