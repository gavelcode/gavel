package v1integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	"github.com/usegavel/gavel/core/casefile/application/getsource"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	"github.com/usegavel/gavel/core/casefile/domain/repositories"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type projectStore struct {
	mu      sync.Mutex
	byKey   map[string]*projectgetbykey.ProjectDetail
	byID    map[string]*projectgetbykey.ProjectDetail
	created map[string]time.Time
	clock   func() time.Time
	limits  *limitRecorder
}

func newProjectStore(clock func() time.Time) *projectStore {
	return &projectStore{
		byKey:   make(map[string]*projectgetbykey.ProjectDetail),
		byID:    make(map[string]*projectgetbykey.ProjectDetail),
		created: make(map[string]time.Time),
		clock:   clock,
	}
}

func (s *projectStore) put(project *projectgetbykey.ProjectDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byKey[project.Key] = project
	s.byID[project.ID] = project
	if _, ok := s.created[project.Key]; !ok {
		s.created[project.Key] = s.clock()
	}
}

func (s *projectStore) GetByKey(_ context.Context, _ tenant.TenantID, key string) (*projectgetbykey.ProjectDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.byKey[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", failure.New("project not found", failure.NotFound), key)
	}
	return p, nil
}

func (s *projectStore) IDOf(ctx context.Context, tenantID tenant.TenantID, key string) (string, error) {
	detail, err := s.GetByKey(ctx, tenantID, key)
	if err != nil {
		return "", err
	}
	return detail.ID, nil
}

func (s *projectStore) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		if project, ok := s.byID[id.String()]; ok {
			keys[id.String()] = project.Key
		}
	}
	return keys, nil
}

func (s *projectStore) List(_ context.Context, _ tenant.TenantID, limit, offset int) ([]projectlist.ProjectSummary, int, error) {
	s.limits.record(limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.byKey))
	for k := range s.byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return s.created[keys[i]].After(s.created[keys[j]]) })
	total := len(keys)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	out := make([]projectlist.ProjectSummary, 0, end-offset)
	for _, k := range keys[offset:end] {
		detail := s.byKey[k]
		out = append(out, projectlist.ProjectSummary{
			ID:            detail.ID,
			Key:           detail.Key,
			Name:          detail.Name,
			DefaultBranch: detail.DefaultBranch,
			LatestVerdict: detail.LatestVerdict,
			TotalFindings: detail.TotalFindings,
			CreatedAt:     detail.CreatedAt,
		})
	}
	return out, total, nil
}

type casefileStore struct {
	mu        sync.Mutex
	byID      map[string]*casefileget.CaseFileDetail
	byProject map[string][]string
	findings  []findinglist.FindingView
	limits    *limitRecorder
}

func newCaseFileStore() *casefileStore {
	return &casefileStore{
		byID:      make(map[string]*casefileget.CaseFileDetail),
		byProject: make(map[string][]string),
	}
}

func (s *casefileStore) putDetail(d *casefileget.CaseFileDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[d.ID] = d
	s.byProject[d.ProjectID] = append(s.byProject[d.ProjectID], d.ID)
}

func (s *casefileStore) putFinding(f findinglist.FindingView) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.findings = append(s.findings, f)
}

func (s *casefileStore) GetByID(_ context.Context, _ tenant.TenantID, caseFileID casefilevo.CaseFileID) (*casefileget.CaseFileDetail, error) {
	id := caseFileID.String()
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", failure.New("casefile not found", failure.NotFound), id)
	}
	return d, nil
}

func (s *casefileStore) listSummaries(filters casefilelist.Filters, limit, offset int) ([]casefilelist.CaseFileSummary, int, error) {
	projectID := filters.ProjectID.String()
	s.limits.record(limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := s.byProject[projectID]
	total := len(ids)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	out := make([]casefilelist.CaseFileSummary, 0, end-offset)
	for _, id := range ids[offset:end] {
		d := s.byID[id]
		out = append(out, casefilelist.CaseFileSummary{
			ID: d.ID, ProjectID: d.ProjectID, CommitSHA: d.CommitSHA, Branch: d.Branch,
			StartedAt: d.StartedAt, VerdictOutcome: d.VerdictOutcome, TotalFindings: d.TotalFindings,
			NewFindings: d.NewFindings, ExistingFindings: d.ExistingFindings, ResolvedFindings: d.ResolvedFindings,
			CoveragePercent: d.CoveragePercent, CreatedAt: d.CreatedAt,
		})
	}
	return out, total, nil
}

func (s *casefileStore) List(_ context.Context, _ tenant.TenantID, filters findinglist.Filters, limit, offset int) ([]findinglist.FindingView, int, error) {
	s.limits.record(limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	matches := make([]findinglist.FindingView, 0, len(s.findings))
	for _, finding := range s.findings {
		if !filters.Severity.IsZero() && finding.Severity != filters.Severity.String() {
			continue
		}
		if filters.Tool != "" && finding.Tool != filters.Tool {
			continue
		}
		if filters.FilePath != "" && !strings.Contains(strings.ToLower(finding.FilePath), strings.ToLower(filters.FilePath)) {
			continue
		}
		matches = append(matches, finding)
	}
	total := len(matches)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matches[offset:end], total, nil
}

type pleadingStore struct {
	mu        sync.Mutex
	byID      map[string]*pleadingget.PleadingDetail
	byProject map[string][]string
	limits    *limitRecorder
}

func newPleadingStore() *pleadingStore {
	return &pleadingStore{
		byID:      make(map[string]*pleadingget.PleadingDetail),
		byProject: make(map[string][]string),
	}
}

func (s *pleadingStore) putDetail(d *pleadingget.PleadingDetail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[d.ID] = d
	s.byProject[d.ProjectID] = append(s.byProject[d.ProjectID], d.ID)
}

func (s *pleadingStore) GetByID(_ context.Context, _ tenant.TenantID, pleadingID valueobjects.PleadingID) (*pleadingget.PleadingDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[pleadingID.String()]
	if !ok {
		return nil, fmt.Errorf("%w: %s", aggregates.ErrPleadingNotFound, pleadingID)
	}
	return d, nil
}

func (s *pleadingStore) ListByProject(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID, _ []projectvo.ProjectID, limit, offset int) ([]pleadinglist.PleadingSummary, int, error) {
	s.limits.record(limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := s.byProject[projectID.String()]
	if projectID.IsZero() {
		ids = nil
		for _, list := range s.byProject {
			ids = append(ids, list...)
		}
	}
	out := make([]pleadinglist.PleadingSummary, 0, len(ids))
	for _, id := range ids {
		detail := s.byID[id]
		out = append(out, pleadinglist.PleadingSummary{
			ID: detail.ID, ProjectID: detail.ProjectID, Number: detail.Number, Title: detail.Title, Petitioner: detail.Petitioner,
			SourceBranch: detail.SourceBranch, TargetBranch: detail.TargetBranch, CommitSHA: detail.CommitSHA, RunBranch: detail.RunBranch,
			FiledAt: detail.FiledAt, AmendedAt: detail.AmendedAt,
		})
	}
	total := len(out)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return out[offset:end], total, nil
}

func (s *pleadingStore) VerdictOf(_ context.Context, _ tenant.TenantID, projectID, commitSHA, _ string) (*pleadingget.GateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, detail := range s.byID {
		if detail.ProjectID == projectID && detail.CommitSHA == commitSHA {
			return detail.GateResult, nil
		}
	}
	return nil, nil
}

func (s *pleadingStore) VerdictsOf(context.Context, tenant.TenantID, []pleadinglist.ProjectCommit) (map[pleadinglist.ProjectCommit]pleadinglist.GateResult, error) {
	return nil, nil
}

type searchStore struct {
	limits *limitRecorder
}

func (s *searchStore) Find(_ context.Context, _ tenant.TenantID, _ string, limit int) ([]find.SearchResult, error) {
	s.limits.record(limit)
	return nil, nil
}

type everyRunJudged struct{}

func (everyRunJudged) JudgedRunOf(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, commit valueobjects.Commit, branch valueobjects.RunBranch) (valueobjects.JudgedRun, bool, error) {
	run, err := valueobjects.NewJudgedRun(commit, branch, time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC), time.Date(2026, time.June, 6, 9, 0, 0, 0, time.UTC))
	if err != nil {
		return valueobjects.JudgedRun{}, false, fmt.Errorf("build the run of the fake: %w", err)
	}
	return run, true, nil
}

type keyOfEveryProject struct{}

func (keyOfEveryProject) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	keys := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		keys[id.String()] = "core"
	}
	return keys, nil
}

type sourceStore struct {
	mu    sync.Mutex
	runs  repositories.CaseFileRepository
	files map[string]string
}

func newSourceStore(runs repositories.CaseFileRepository) *sourceStore {
	return &sourceStore{runs: runs, files: make(map[string]string)}
}

func (s *sourceStore) Save(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, files []savesource.SourceFile) error {
	if _, err := s.runs.FindByID(ctx, tenantID, caseFileID); err != nil {
		return fmt.Errorf("find the case file %s: %w", caseFileID, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, file := range files {
		s.files[caseFileID.String()+":"+file.Path.String()] = file.Content
	}
	return nil
}

func (s *sourceStore) Find(ctx context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, path casefilevo.SourcePath) (getsource.Result, error) {
	if _, err := s.runs.FindByID(ctx, tenantID, caseFileID); err != nil {
		return getsource.Result{}, fmt.Errorf("find the case file %s: %w", caseFileID, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	content, ok := s.files[caseFileID.String()+":"+path.String()]
	if !ok {
		return getsource.Result{}, fmt.Errorf("%w: %s", getsource.ErrSourceNotFound, path)
	}
	return getsource.Result{Content: content}, nil
}

type keyIndexedProjects struct {
	*memproject.ProjectRepository
}

func newKeyIndexedProjects() *keyIndexedProjects {
	return &keyIndexedProjects{ProjectRepository: memproject.NewProjectRepository()}
}

type noAnalyses struct{}

func (noAnalyses) OfProjects(context.Context, tenant.TenantID, []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	return map[string]latestanalysis.Analysis{}, nil
}

type noGavelspaceProjects struct{}

func (noGavelspaceProjects) ProjectIDsOf(context.Context, tenant.TenantID, string) ([]projectvo.ProjectID, error) {
	return nil, nil
}

type noPleadingGavelspaceProjects struct{}

func (noPleadingGavelspaceProjects) ProjectIDsOf(context.Context, tenant.TenantID, string) ([]projectvo.ProjectID, error) {
	return nil, nil
}

type limitRecorder struct {
	mu     sync.Mutex
	limits []int
}

func (r *limitRecorder) record(limit int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limits = append(r.limits, limit)
}

func (r *limitRecorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limits = nil
}

func (r *limitRecorder) seen() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]int(nil), r.limits...)
}

type limitedTokenFinder struct {
	inner  authlistmytokens.Finder
	limits *limitRecorder
}

func newLimitedTokenFinder(inner authlistmytokens.Finder, limits *limitRecorder) *limitedTokenFinder {
	return &limitedTokenFinder{inner: inner, limits: limits}
}

func (f *limitedTokenFinder) ListOfUser(ctx context.Context, userID user.UserID, limit, offset int) ([]authlistmytokens.TokenRecord, int, error) {
	f.limits.record(limit)
	records, total, err := f.inner.ListOfUser(ctx, userID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list the tokens of the user: %w", err)
	}
	return records, total, nil
}

type limitedMemberFinder struct {
	inner  listmembers.Finder
	limits *limitRecorder
}

func newLimitedMemberFinder(inner listmembers.Finder, limits *limitRecorder) *limitedMemberFinder {
	return &limitedMemberFinder{inner: inner, limits: limits}
}

func (f *limitedMemberFinder) Find(ctx context.Context, tenantID tenant.TenantID, text string, limit, offset int) ([]listmembers.Member, int, error) {
	f.limits.record(limit)
	records, total, err := f.inner.Find(ctx, tenantID, text, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("find the members of the organization: %w", err)
	}
	return records, total, nil
}

type everyProjectOnMain struct{}

func (everyProjectOnMain) FollowedBranchesOf(context.Context, tenant.TenantID, []projectvo.ProjectID) ([]findinglist.ProjectBranch, error) {
	branch, err := casefilevo.NewBranch("main")
	if err != nil {
		return nil, fmt.Errorf("main branch: %w", err)
	}
	return []findinglist.ProjectBranch{{ProjectID: projectvo.NewProjectID(uuid.New()), Branch: branch}}, nil
}

type casefileSummaries struct{ store *casefileStore }

func (summaries casefileSummaries) List(_ context.Context, _ tenant.TenantID, filters casefilelist.Filters, limit, offset int) ([]casefilelist.CaseFileSummary, int, error) {
	return summaries.store.listSummaries(filters, limit, offset)
}

type noFindingsHistory struct{}

func (noFindingsHistory) TotalsByDay(_ context.Context, _ tenant.TenantID, _ []findinglist.ProjectBranch, days []time.Time) ([]findingshistory.Day, error) {
	items := make([]findingshistory.Day, 0, len(days))
	for _, day := range days {
		items = append(items, findingshistory.Day{Date: day})
	}
	return items, nil
}

type oneGavelspaceProject struct{}

func (oneGavelspaceProject) ProjectIDsOf(context.Context, tenant.TenantID, string) ([]projectvo.ProjectID, error) {
	return []projectvo.ProjectID{projectvo.NewProjectID(uuid.New())}, nil
}

const contractMaxLimit = 200

type contractOperation struct {
	path string
	id   string
}

func operationsDeclaringLimit(t *testing.T) []contractOperation {
	t.Helper()
	rf, err := runfiles.New()
	require.NoError(t, err)
	dir, err := rf.Rlocation("_main/openapi/v1")
	require.NoError(t, err)

	docs := map[string]map[string]any{}
	load := func(name string) map[string]any {
		if doc, ok := docs[name]; ok {
			return doc
		}
		raw := readContract(t, filepath.Join(dir, name))
		var doc map[string]any
		require.NoError(t, yaml.Unmarshal(raw, &doc))
		docs[name] = doc
		return doc
	}

	root := load("openapi.yaml")
	paths, ok := root["paths"].(map[string]any)
	require.True(t, ok)

	var out []contractOperation
	for path, item := range paths {
		resolved := resolvePathItem(t, load, item)
		get, ok := resolved["get"].(map[string]any)
		if !ok {
			continue
		}
		if !declaresLimit(resolved["parameters"]) && !declaresLimit(get["parameters"]) {
			continue
		}
		id, _ := get["operationId"].(string)
		out = append(out, contractOperation{path: path, id: id})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

func resolvePathItem(t *testing.T, load func(string) map[string]any, item any) map[string]any {
	t.Helper()
	node, ok := item.(map[string]any)
	require.True(t, ok)
	ref, isRef := node["$ref"].(string)
	if !isRef {
		return node
	}
	file, pointer, found := strings.Cut(ref, "#")
	require.True(t, found, ref)
	var current any = load(file)
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		next, ok := current.(map[string]any)
		require.True(t, ok, ref)
		current = next[part]
	}
	resolved, ok := current.(map[string]any)
	require.True(t, ok, ref)
	return resolved
}

func declaresLimit(parameters any) bool {
	list, ok := parameters.([]any)
	if !ok {
		return false
	}
	for _, entry := range list {
		param, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		ref, _ := param["$ref"].(string)
		if strings.HasSuffix(ref, "/parameters/Limit") || param["name"] == "limit" {
			return true
		}
	}
	return false
}

func exampleRequestPath(path string) string {
	replacer := strings.NewReplacer("{key}", "core", "{name}", "core", "{id}", "00000000-0000-0000-0000-000000000001")
	return replacer.Replace(path)
}

func TestEveryListOfTheContractCapsTheLimitItSendsToItsFinder(t *testing.T) {
	operations := operationsDeclaringLimit(t)
	require.GreaterOrEqual(t, len(operations), 8)

	for _, operation := range operations {
		t.Run(operation.id, func(t *testing.T) {
			fixture := newTestFixture(t)
			cookie := fixture.loginCookie(t, adminEmail, adminPassword)
			projectID := seedProject(fixture, "core", "Core")
			fixture.limits.reset()

			query := url.Values{"limit": {"100000"}, "q": {"core"}, "project_id": {projectID}}
			path := strings.ReplaceAll(exampleRequestPath(operation.path), "00000000-0000-0000-0000-000000000001", fixture.viewer.ID().String())
			res := fixture.do(t, http.MethodGet, path+"?"+query.Encode(), nil, cookie)
			require.Less(t, res.Code, http.StatusInternalServerError, res.Body.String())

			seen := fixture.limits.seen()
			require.NotEmpty(t, seen, "%s never reached a finder: %d %s", operation.id, res.Code, res.Body.String())
			for _, limit := range seen {
				require.LessOrEqual(t, limit, contractMaxLimit, operation.id)
			}
		})
	}
}

func TestAListAnswersTheCappedPageAndAnExtraCursorForTheRest(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	for i := 0; i < contractMaxLimit+5; i++ {
		seedProject(fixture, fmt.Sprintf("p%03d", i), "P")
	}

	res := fixture.do(t, http.MethodGet, "/projects?limit=100000", nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items      []any   `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Items, contractMaxLimit)
	require.NotNil(t, body.NextCursor)
}

func readContract(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return raw
}

type everyProjectKnown struct{}

func (everyProjectKnown) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	keys := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		keys[id.String()] = "known"
	}
	return keys, nil
}

func TestEveryListRefusesACursorThatIsNotANextCursor(t *testing.T) {
	operations := operationsDeclaringLimit(t)
	require.GreaterOrEqual(t, len(operations), 8)

	for _, operation := range operations {
		if operation.path == "/search" {
			continue
		}
		t.Run(operation.id, func(t *testing.T) {
			fixture := newTestFixture(t)
			cookie := fixture.loginCookie(t, adminEmail, adminPassword)
			projectID := seedProject(fixture, "core", "Core")
			path := strings.ReplaceAll(exampleRequestPath(operation.path), "00000000-0000-0000-0000-000000000001", fixture.viewer.ID().String())

			res := fixture.do(t, http.MethodGet, path+"?"+url.Values{"cursor": {"zzz"}, "project_id": {projectID}}.Encode(), nil, cookie)

			assert.Equal(t, http.StatusBadRequest, res.Code, res.Body.String())
			assert.Contains(t, res.Body.String(), "next_cursor")
		})
	}
}
