package v1integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apiv1 "github.com/usegavel/gavel/apps/server/internal/api/v1"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getbaseline"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	memcasefile "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilev1 "github.com/usegavel/gavel/core/casefile/userinterface/api"
	iamchangepw "github.com/usegavel/gavel/core/iam/application/changepassword"
	iamcreateuser "github.com/usegavel/gavel/core/iam/application/createuser"
	iamissuetoken "github.com/usegavel/gavel/core/iam/application/issuetoken"
	iamlistmytokens "github.com/usegavel/gavel/core/iam/application/listmytokens"
	iamlogin "github.com/usegavel/gavel/core/iam/application/login"
	iamresolveprincipal "github.com/usegavel/gavel/core/iam/application/resolveprincipal"
	iamrevoketoken "github.com/usegavel/gavel/core/iam/application/revoketoken"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/tenant"
	"github.com/usegavel/gavel/core/iam/domain/aggregates/user"
	tenantvo "github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	uservo "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/iam/iamtest"
	memiam "github.com/usegavel/gavel/core/iam/infrastructure/memory"
	iamv1 "github.com/usegavel/gavel/core/iam/userinterface/api"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	opsv1 "github.com/usegavel/gavel/core/platform/userinterface/api/ops"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	pleadingv1 "github.com/usegavel/gavel/core/pleading/userinterface/api"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	"github.com/usegavel/gavel/core/project/application/projectview"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	projectv1 "github.com/usegavel/gavel/core/project/userinterface/api"
)

type repoBackedCaseFileFinder struct {
	repo *memcasefile.CaseFileRepository
}

func (finder *repoBackedCaseFileFinder) GetByID(ctx context.Context, tenantID tenantvo.TenantID, id string) (*casefileget.CaseFileDetail, error) {
	cfID, err := valueobjects.ParseCaseFileID(id)
	if err != nil {
		return nil, err
	}
	caseFile, err := finder.repo.FindByID(ctx, tenantID, cfID)
	if err != nil {
		return nil, err
	}
	detail := &casefileget.CaseFileDetail{
		ID:        caseFile.ID().String(),
		ProjectID: caseFile.ProjectID().String(),
		CommitSHA: caseFile.CommitSHA(),
		Branch:    caseFile.Branch(),
		StartedAt: caseFile.StartedAt(),
		CreatedAt: caseFile.StartedAt(),
	}
	if v, ok := caseFile.Verdict(); ok {
		detail.VerdictOutcome = v.Outcome().String()
		for _, r := range v.Rulings() {
			detail.Rulings = append(detail.Rulings, casefileget.RulingView{
				Subtype: r.Subtype().String(),
				Passed:  r.Passed(),
				Detail:  r.Detail(),
			})
		}
	}
	for _, evItem := range caseFile.Evidences() {
		detail.Evidences = append(detail.Evidences, casefileget.EvidenceSummary{
			ID:          evItem.ID().String(),
			Subtype:     evItem.Subtype().String(),
			Source:      evItem.Source(),
			CollectedAt: evItem.CollectedAt(),
		})
		if fc, ok := evItem.Content().(finding.Content); ok {
			detail.TotalFindings += len(fc.Findings())
		}
		if cc, ok := evItem.Content().(coverage.Content); ok && cc.TotalLines() > 0 {
			pct := float64(cc.CoveredLines()) / float64(cc.TotalLines()) * 100
			detail.CoveragePercent = &pct
		}
	}
	return detail, nil
}

func (finder *repoBackedCaseFileFinder) ListByProject(_ context.Context, _ tenantvo.TenantID, _, _ string, _, _ int) ([]casefilelist.CaseFileSummary, int, error) {
	return nil, 0, nil
}

func (finder *repoBackedCaseFileFinder) List(_ context.Context, _ tenantvo.TenantID, _ findinglist.Filters, _, _ int) ([]findinglist.FindingView, int, error) {
	return nil, 0, nil
}

type repoBackedProjectFinder struct {
	repo *memproject.ProjectRepository
}

func (finder *repoBackedProjectFinder) GetByKey(ctx context.Context, tenantID tenantvo.TenantID, key string) (*projectview.ProjectDetail, error) {
	project, err := finder.repo.FindByKey(ctx, tenantID, key)
	if err != nil {
		return nil, err
	}
	return &projectview.ProjectDetail{
		ID:            project.ID().String(),
		Key:           project.Key(),
		Name:          project.Name(),
		DefaultBranch: "main",
		TargetPattern: project.TargetPattern(),
		CreatedAt:     testNow,
	}, nil
}

func (finder *repoBackedProjectFinder) List(_ context.Context, _ tenantvo.TenantID, _, _ int) ([]projectlist.ProjectSummary, int, error) {
	return nil, 0, nil
}

func newServerModeServer(t *testing.T) (*httptest.Server, *memiam.SessionRepository) {
	t.Helper()
	ctx := context.Background()

	tenants := memiam.NewTenantRepository()
	users := memiam.NewUserRepository()
	sessions := memiam.NewSessionRepository()
	tokens := memiam.NewAPITokenRepository()
	hasher := memiam.NewFakeHasher()
	secrets := memiam.NewFakeSecretGenerator()

	slug, _ := tenantvo.NewSlug("default")
	defaultTenant, _ := tenant.NewTenant(slug, iamtest.TenantDisplayName(t, "Default"), testNow)
	defaultTenant.ClearEvents()
	require.NoError(t, tenants.Save(ctx, defaultTenant))

	email, _ := uservo.NewEmail(adminEmail)
	hash, _ := hasher.Hash(adminPassword)
	admin, _ := user.NewUser(defaultTenant.ID(), email, iamtest.UserDisplayName(t, "Admin"), uservo.RoleAdmin, hash, iamtest.PasswordChange(false), testNow)
	admin.ClearEvents()
	require.NoError(t, users.Save(ctx, admin))

	loginH := iamlogin.NewHandler(tenants, users, sessions, hasher, secrets)
	changePwH := iamchangepw.NewHandler(users, sessions, hasher)
	issueTokenH := iamissuetoken.NewHandler(users, tokens, secrets)
	revokeTokenH := iamrevoketoken.NewHandler(tokens)
	listTokensH := iamlistmytokens.NewHandler(tokens)
	createUserH := iamcreateuser.NewHandler(tenants, users, hasher)
	resolveH := iamresolveprincipal.NewHandler(users, sessions, tokens)

	clock := func() time.Time { return testNow }

	projRepo := memproject.NewProjectRepository()
	projFinder := &repoBackedProjectFinder{repo: projRepo}
	projListH := projectlist.NewHandler(projFinder)
	projGetH := projectgetbykey.NewHandler(projFinder)
	projCreateH := projectcreate.NewHandler(projRepo)

	cfRepo := memcasefile.NewCaseFileRepository()
	cfFinder := &repoBackedCaseFileFinder{repo: cfRepo}
	cfCreateH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo))
	cfIngestH := ingestevidence.NewHandler(cfRepo)
	cfGetH := casefileget.NewHandler(cfFinder)
	cfListH := casefilelist.NewHandler(cfFinder)
	findListH := findinglist.NewHandler(cfFinder)
	baselineRepo := memcasefile.NewBaselineRepository()
	cfFinalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselineRepo, nil)

	plMemRepo := newPleadingMemRepo()
	plFileH := pleadingfile.NewHandler(plMemRepo)

	cookie := auth.SessionCookie{Name: sessionCookieName, Secure: false, TTL: 24 * time.Hour}
	authMw := auth.NewMiddleware(resolveH, cookie, clock)

	server := &apiv1.Server{
		CaseFileHandler: casefilev1.New(casefilev1.Deps{
			ListCaseFiles:       cfListH,
			GetCaseFile:         cfGetH,
			ListFindings:        findListH,
			GetBaseline:         getbaseline.NewHandler(judgingPolicies(projRepo), baselineRepo),
			CreateCaseFile:      cfCreateH,
			IngestEvidence:      cfIngestH,
			FinalizeCaseFile:    cfFinalizeH,
			ResolveProjectByKey: projGetH,
			Now:                 clock,
		}),
		IAMHandler: iamv1.New(iamv1.Deps{
			Login:          loginH,
			ChangePassword: changePwH,
			IssueToken:     issueTokenH,
			RevokeToken:    revokeTokenH,
			ListMyTokens:   listTokensH,
			CreateUser:     createUserH,
			Cookie:         cookie,
			DefaultTenant:  "default",
			Now:            clock,
		}),
		OpsHandler: opsv1.New(),
		PleadingHandler: pleadingv1.New(pleadingv1.Deps{
			FilePleading:        plFileH,
			ResolveProjectByKey: projGetH,
		}),
		ProjectHandler: projectv1.New(projectv1.Deps{
			ListProjects:  projListH,
			CreateProject: projCreateH,
			GetProject:    projGetH,
		}),
	}
	mux := apiv1.NewMux(server, authMw)

	root := chi.NewRouter()
	root.Mount("/api/v1", mux)
	ts := httptest.NewServer(root)
	t.Cleanup(ts.Close)
	return ts, sessions
}

func serverModeLogin(t *testing.T, testServer *httptest.Server) string {
	t.Helper()
	return serverModeLoginWithScopes(t, testServer, `["ingest","project_sync"]`)
}

func serverModeLoginWithScopes(t *testing.T, testServer *httptest.Server, scopes string) string {
	t.Helper()
	loginReq := `{"email":"` + adminEmail + `","password":"` + adminPassword + `"}`
	resp, err := testServer.Client().Post(testServer.URL+"/api/v1/sessions", "application/json", bytes.NewBufferString(loginReq))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, 200, resp.StatusCode)

	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	require.NotNil(t, sessionCookie)

	tokenReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, testServer.URL+"/api/v1/me/tokens", bytes.NewBufferString(`{"name":"ci","scopes":`+scopes+`}`))
	require.NoError(t, err)
	tokenReq.Header.Set("Content-Type", "application/json")
	tokenReq.AddCookie(sessionCookie)
	tokenResp, err := testServer.Client().Do(tokenReq)
	require.NoError(t, err)
	defer func() { _ = tokenResp.Body.Close() }()
	require.Equal(t, 201, tokenResp.StatusCode)

	var tokenResult struct{ Token string }
	require.NoError(t, json.NewDecoder(tokenResp.Body).Decode(&tokenResult))
	return tokenResult.Token
}

func TestServerMode_SubmitAndFinalize(t *testing.T) {
	testServer, _ := newServerModeServer(t)
	token := serverModeLogin(t, testServer)
	cli := newServerClient(t, testServer.URL, token)
	ctx := context.Background()

	projectID, err := cli.CreateProject(ctx, "myapp", "My App", "//app/...")
	require.NoError(t, err)
	found, err := cli.FindProject(ctx, "myapp")
	require.NoError(t, err)
	require.Equal(t, projectID, found)

	caseFileID, err := cli.OpenCaseFile(ctx, projectID, "abc123", "main")
	require.NoError(t, err)
	require.NotEmpty(t, caseFileID)

	evidence := evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "golangci-lint",
		CollectedAt: testNow,
		Findings: []evidencedto.Finding{{
			Tool: "golangci-lint", RuleID: "errcheck", Severity: "warning",
			FilePath: "main.go", Line: 42, Message: "error return not checked", FingerprintID: "fp-001",
		}},
	}
	err = cli.IngestEvidence(ctx, caseFileID, evidence)
	require.NoError(t, err)

	verdict := sendtoserver.Verdict{
		Outcome:     "pass",
		EvaluatedAt: testNow,
	}
	counters := sendtoserver.Counters{FindingsCount: 1}
	require.NoError(t, cli.Finalize(ctx, caseFileID, verdict, counters))

	stored := fetchCaseFile(t, testServer, token, caseFileID)
	assert.Equal(t, "pass", stored.VerdictOutcome)
	assert.Equal(t, 1, stored.TotalFindings)
}

func TestServerMode_AutoCreateAndFetch(t *testing.T) {
	testServer, _ := newServerModeServer(t)
	token := serverModeLogin(t, testServer)
	cli := newServerClient(t, testServer.URL, token)
	ctx := context.Background()

	_, err := cli.FindProject(ctx, "nonexistent")
	require.Error(t, err)

	created, err := cli.CreateProject(ctx, "synced", "Synced", "//synced/...")
	require.NoError(t, err)

	fetched, err := cli.FindProject(ctx, "synced")
	require.NoError(t, err)
	assert.Equal(t, created, fetched)
}

func TestServerMode_FilePleading(t *testing.T) {
	testServer, _ := newServerModeServer(t)
	token := serverModeLoginWithScopes(t, testServer, `["ingest","project_sync","admin"]`)
	cli := newServerClient(t, testServer.URL, token)
	ctx := context.Background()

	_, err := cli.CreateProject(ctx, "prtest", "PR Test", "//pr/...")
	require.NoError(t, err)

	err = cli.FilePleading(ctx, sendtoserver.PleadingFiling{
		Project: "prtest", Number: 42, Title: "Fix the bug", Petitioner: "dev",
		SourceBranch: "feature/fix", TargetBranch: "main", CommitSHA: "abc123",
	})
	require.NoError(t, err)

}

func TestServerMode_PrecomputedVerdictFail(t *testing.T) {
	testServer, _ := newServerModeServer(t)
	token := serverModeLogin(t, testServer)
	cli := newServerClient(t, testServer.URL, token)
	ctx := context.Background()

	projectID, err := cli.CreateProject(ctx, "precomp", "Precomputed", "//precomp/...")
	require.NoError(t, err)

	caseFileID, err := cli.OpenCaseFile(ctx, projectID, "abc123", "main")
	require.NoError(t, err)

	evidence := evidencedto.Evidence{
		Subtype: "code_quality", Source: "golangci-lint", CollectedAt: testNow,
		Findings: []evidencedto.Finding{{
			Tool: "golangci-lint", RuleID: "errcheck", Severity: "error",
			FilePath: "main.go", Line: 42, Message: "unchecked error", FingerprintID: "fp-001",
		}},
	}
	err = cli.IngestEvidence(ctx, caseFileID, evidence)
	require.NoError(t, err)

	verdict := sendtoserver.Verdict{
		Outcome:     "fail",
		EvaluatedAt: testNow,
		Rulings: []sendtoserver.Ruling{
			{Subtype: "code_quality", Passed: false, Detail: "1 error (max 0)"},
		},
	}
	counters := sendtoserver.Counters{
		FindingsCount:   1,
		CoveragePercent: 0,
		NewCount:        1,
		ExistingCount:   0,
		ResolvedCount:   0,
		HasTracking:     false,
	}
	require.NoError(t, cli.Finalize(ctx, caseFileID, verdict, counters))

	stored := fetchCaseFile(t, testServer, token, caseFileID)
	assert.Equal(t, "fail", stored.VerdictOutcome, "server must store the pre-computed verdict, not re-evaluate")
	require.Len(t, stored.Rulings, 1)
	assert.Equal(t, "code_quality", stored.Rulings[0].Subtype)
	assert.False(t, stored.Rulings[0].Passed)
	assert.Equal(t, "1 error (max 0)", stored.Rulings[0].Detail)
	assert.Equal(t, 1, stored.TotalFindings)
}

func TestServerMode_RoundTrip_DashboardSeesPrecomputedVerdict(t *testing.T) {
	testServer, _ := newServerModeServer(t)
	token := serverModeLogin(t, testServer)
	cli := newServerClient(t, testServer.URL, token)
	ctx := context.Background()

	projectID, err := cli.CreateProject(ctx, "roundtrip", "Round Trip", "//rt/...")
	require.NoError(t, err)

	caseFileID, err := cli.OpenCaseFile(ctx, projectID, "commit-rt", "main")
	require.NoError(t, err)

	evidence := evidencedto.Evidence{
		Subtype: "code_quality", Source: "golangci-lint", CollectedAt: testNow,
		Findings: []evidencedto.Finding{
			{Tool: "golangci-lint", RuleID: "errcheck", Severity: "error", FilePath: "main.go", Line: 10, Message: "unchecked error", FingerprintID: "fp-rt-1"},
			{Tool: "golangci-lint", RuleID: "unused", Severity: "warning", FilePath: "util.go", Line: 5, Message: "unused var", FingerprintID: "fp-rt-2"},
		},
	}
	err = cli.IngestEvidence(ctx, caseFileID, evidence)
	require.NoError(t, err)

	covEv := evidencedto.Evidence{
		Subtype: "coverage", Source: "go-coverage", CollectedAt: testNow,
		Coverage: &evidencedto.Coverage{TotalLines: 200, CoveredLines: 170},
	}
	err = cli.IngestEvidence(ctx, caseFileID, covEv)
	require.NoError(t, err)

	verdict := sendtoserver.Verdict{
		Outcome:     "fail",
		EvaluatedAt: testNow,
		Rulings: []sendtoserver.Ruling{
			{Subtype: "code_quality", Passed: false, Detail: "2 errors (max 0)"},
			{Subtype: "coverage", Passed: true, Detail: "85.0% (min 80%)"},
		},
	}
	counters := sendtoserver.Counters{
		FindingsCount:   2,
		CoveragePercent: 85.0,
		NewCount:        1,
		ExistingCount:   1,
		ResolvedCount:   3,
		HasTracking:     true,
	}
	require.NoError(t, cli.Finalize(ctx, caseFileID, verdict, counters))

	req, _ := http.NewRequest("GET", testServer.URL+"/api/v1/casefiles/"+caseFileID, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := testServer.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, 200, resp.StatusCode)

	var caseFileView struct {
		VerdictOutcome   string   `json:"verdict_outcome"`
		TotalFindings    int      `json:"total_findings"`
		NewFindings      int      `json:"new_findings"`
		ExistingFindings int      `json:"existing_findings"`
		ResolvedFindings int      `json:"resolved_findings"`
		CoveragePercent  *float64 `json:"coverage_percent"`
		Rulings          []struct {
			Subtype string `json:"subtype"`
			Passed  bool   `json:"passed"`
			Detail  string `json:"detail"`
		} `json:"rulings"`
		Evidences []struct {
			Subtype string `json:"subtype"`
		} `json:"evidences"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&caseFileView))

	assert.Equal(t, "fail", caseFileView.VerdictOutcome, "dashboard must show the CLI's verdict, not a server-side re-evaluation")
	assert.Equal(t, 2, caseFileView.TotalFindings)
	require.NotNil(t, caseFileView.CoveragePercent)
	assert.InDelta(t, 85.0, *caseFileView.CoveragePercent, 0.1)

	require.Len(t, caseFileView.Rulings, 2)
	assert.Equal(t, "code_quality", caseFileView.Rulings[0].Subtype)
	assert.False(t, caseFileView.Rulings[0].Passed)
	assert.Equal(t, "2 errors (max 0)", caseFileView.Rulings[0].Detail)
	assert.Equal(t, "coverage", caseFileView.Rulings[1].Subtype)
	assert.True(t, caseFileView.Rulings[1].Passed)

	require.Len(t, caseFileView.Evidences, 2, "both evidence pieces must be stored")
}

func TestServerMode_BaselineDelta(t *testing.T) {
	testServer, _ := newServerModeServer(t)
	token := serverModeLogin(t, testServer)
	cli := newServerClient(t, testServer.URL, token)
	ctx := context.Background()

	projectID, err := cli.CreateProject(ctx, "deltatest", "Delta", "//delta/...")
	require.NoError(t, err)

	evidence := evidencedto.Evidence{
		Subtype: "code_quality", Source: "lint", CollectedAt: testNow,
		Findings: []evidencedto.Finding{{
			Tool: "lint", RuleID: "err", Severity: "warning",
			FilePath: "main.go", Line: 10, Message: "x", FingerprintID: "fp-100",
		}},
	}

	passVerdict := sendtoserver.Verdict{Outcome: "pass", EvaluatedAt: testNow}
	zeroCounts := sendtoserver.Counters{FindingsCount: 1}

	cfID1, err := cli.OpenCaseFile(ctx, projectID, "commit1", "main")
	require.NoError(t, err)
	err = cli.IngestEvidence(ctx, cfID1, evidence)
	require.NoError(t, err)
	require.NoError(t, cli.Finalize(ctx, cfID1, passVerdict, zeroCounts))
	assert.Equal(t, "pass", fetchCaseFile(t, testServer, token, cfID1).VerdictOutcome)

	cfID2, err := cli.OpenCaseFile(ctx, projectID, "commit2", "main")
	require.NoError(t, err)
	err = cli.IngestEvidence(ctx, cfID2, evidence)
	require.NoError(t, err)
	second := finalizeAndReadDelta(t, testServer, token, cfID2, passVerdict, zeroCounts)
	assert.Equal(t, 0, second.NewCount)
	assert.Equal(t, 1, second.ExistingCount)
}

type storedCaseFile struct {
	VerdictOutcome string `json:"verdict_outcome"`
	TotalFindings  int    `json:"total_findings"`
	Rulings        []struct {
		Subtype string `json:"subtype"`
		Passed  bool   `json:"passed"`
		Detail  string `json:"detail"`
	} `json:"rulings"`
}

func fetchCaseFile(t *testing.T, server *httptest.Server, token, caseFileID string) storedCaseFile {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/api/v1/casefiles/"+caseFileID, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer closeBody(t, resp.Body)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var stored storedCaseFile
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&stored))
	return stored
}

type finalizedDelta struct {
	NewCount      int `json:"new_count"`
	ExistingCount int `json:"existing_count"`
}

func finalizeAndReadDelta(t *testing.T, server *httptest.Server, token, caseFileID string, verdict sendtoserver.Verdict, counters sendtoserver.Counters) finalizedDelta {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"verdict": map[string]any{"outcome": verdict.Outcome, "evaluated_at": verdict.EvaluatedAt},
		"counters": map[string]any{
			"findings_count": counters.FindingsCount, "coverage_percent": counters.CoveragePercent,
			"new_count": counters.NewCount, "existing_count": counters.ExistingCount,
			"resolved_count": counters.ResolvedCount, "has_tracking": counters.HasTracking,
		},
	})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/api/v1/casefiles/"+caseFileID+"/finalize", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer closeBody(t, resp.Body)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var finalized struct {
		Counters finalizedDelta `json:"counters"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&finalized))
	return finalized.Counters
}

func closeBody(t *testing.T, body io.Closer) {
	t.Helper()
	assert.NoError(t, body.Close())
}

func newServerClient(t *testing.T, serverURL, token string) *gavelserver.Client {
	t.Helper()
	client, err := gavelserver.New(serverURL, token)
	require.NoError(t, err)
	return client
}
