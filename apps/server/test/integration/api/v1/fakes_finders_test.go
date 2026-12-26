package v1integration

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	authlistmytokens "github.com/usegavel/gavel/core/authentication/application/listmytokens"
	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/application/listmembers"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	"github.com/usegavel/gavel/core/pleading/domain/aggregates"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/filecoverage"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
	searchquery "github.com/usegavel/gavel/core/supporting/application/search"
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
		if filters.Severity != "" && finding.Severity != filters.Severity {
			continue
		}
		if filters.Tool != "" && finding.Tool != filters.Tool {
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

func (s *pleadingStore) ListByProject(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID, status string, _ []projectvo.ProjectID, limit, offset int) ([]pleadinglist.PleadingSummary, int, error) {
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
		if status != "" && detail.Status != status {
			continue
		}
		out = append(out, pleadinglist.PleadingSummary{
			ID: detail.ID, ProjectID: detail.ProjectID, Number: detail.Number, Title: detail.Title, Petitioner: detail.Petitioner,
			SourceBranch: detail.SourceBranch, TargetBranch: detail.TargetBranch, CommitSHA: detail.CommitSHA, Status: detail.Status,
			CreatedAt: detail.CreatedAt, UpdatedAt: detail.UpdatedAt,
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

func (s *pleadingStore) VerdictOf(_ context.Context, _ tenant.TenantID, projectID, commitSHA string) (*pleadingget.GateResult, error) {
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
	mu       sync.Mutex
	byTenant map[string][]searchquery.SearchResult
	limits   *limitRecorder
}

func newSearchStore() *searchStore {
	return &searchStore{byTenant: make(map[string][]searchquery.SearchResult)}
}

func (s *searchStore) add(tenantID string, result searchquery.SearchResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byTenant[tenantID] = append(s.byTenant[tenantID], result)
}

func (s *searchStore) Find(_ context.Context, tenantID tenant.TenantID, _ string, limit int) ([]searchquery.SearchResult, error) {
	s.limits.record(limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	results := s.byTenant[tenantID.String()]
	if limit > len(results) {
		limit = len(results)
	}
	return results[:limit], nil
}

type pleadingMemRepo struct {
	mu   sync.Mutex
	byID map[string]aggregates.Pleading
}

func newPleadingMemRepo() *pleadingMemRepo {
	return &pleadingMemRepo{byID: make(map[string]aggregates.Pleading)}
}

func (r *pleadingMemRepo) Save(_ context.Context, p aggregates.Pleading) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[p.ID().String()] = p
	return nil
}

func (r *pleadingMemRepo) FindByID(_ context.Context, _ tenant.TenantID, id valueobjects.PleadingID) (aggregates.Pleading, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byID[id.String()]
	if !ok {
		return aggregates.Pleading{}, fmt.Errorf("%w: %s", failure.New("pleading not found", failure.NotFound), id.String())
	}
	return p, nil
}

type blobStore struct {
	byKey map[string][]byte
	types map[string]string
}

func newBlobStore() *blobStore {
	return &blobStore{byKey: make(map[string][]byte), types: make(map[string]string)}
}

func (b *blobStore) put(projectID, commit, path string, content []byte) {
	b.byKey[projectID+":"+commit+":"+path] = content
}

func (b *blobStore) putTyped(projectID, commit, path string, content []byte, contentType string) {
	b.put(projectID, commit, path, content)
	b.types[projectID+":"+commit+":"+path] = contentType
}

func (b *blobStore) Save(_ context.Context, projectID, commit, path string, content []byte, _ string) error {
	b.put(projectID, commit, path, content)
	return nil
}

func (b *blobStore) Fetch(_ context.Context, projectID, commit, path string) ([]byte, string, error) {
	if b == nil {
		return nil, "", fmt.Errorf("%w: blob storage unavailable", failure.New("not configured", failure.NotFound))
	}
	content, ok := b.byKey[projectID+":"+commit+":"+path]
	if !ok {
		return nil, "", fmt.Errorf("%w: %s@%s/%s", failure.New("blob not found", failure.NotFound), projectID, commit, path)
	}
	return content, b.types[projectID+":"+commit+":"+path], nil
}

type keyIndexedProjects struct {
	*memproject.ProjectRepository
	mu       sync.Mutex
	idsByKey map[string]projectvo.ProjectID
}

func newKeyIndexedProjects() *keyIndexedProjects {
	return &keyIndexedProjects{
		ProjectRepository: memproject.NewProjectRepository(),
		idsByKey:          make(map[string]projectvo.ProjectID),
	}
}

func (r *keyIndexedProjects) Save(ctx context.Context, project projectagg.Project) error {
	if err := r.ProjectRepository.Save(ctx, project); err != nil {
		return fmt.Errorf("save project: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.idsByKey[project.Key().String()] = project.ID()
	return nil
}

type noAnalyses struct{}

func (noAnalyses) OfProjects(context.Context, tenant.TenantID, []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	return map[string]latestanalysis.Analysis{}, nil
}

func (r *keyIndexedProjects) FindByKey(ctx context.Context, tenantID tenant.TenantID, key string) (projectagg.Project, error) {
	r.mu.Lock()
	id, ok := r.idsByKey[key]
	r.mu.Unlock()
	if !ok {
		return projectagg.Project{}, fmt.Errorf("%w: %s", projectagg.ErrProjectNotFound, key)
	}
	found, err := r.FindByID(ctx, tenantID, id)
	if err != nil {
		return projectagg.Project{}, fmt.Errorf("find project: %w", err)
	}
	return found, nil
}

type noGavelspaceProjects struct{}

func (noGavelspaceProjects) ProjectIDsOf(context.Context, tenant.TenantID, string) ([]projectvo.ProjectID, error) {
	return nil, nil
}

type noPleadingGavelspaceProjects struct{}

func (noPleadingGavelspaceProjects) ProjectIDsOf(context.Context, tenant.TenantID, string) ([]projectvo.ProjectID, error) {
	return nil, nil
}

type noProjectKeys struct{}

func (noProjectKeys) KeysOf(context.Context, tenant.TenantID, []projectvo.ProjectID) (map[string]string, error) {
	return map[string]string{}, nil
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

type noFileCoverage struct{}

func (noFileCoverage) Fetch(context.Context, tenant.TenantID, uuid.UUID, string) (*filecoverage.Coverage, error) {
	return nil, nil
}

type noFileFindings struct{}

func (noFileFindings) Fetch(context.Context, tenant.TenantID, uuid.UUID, string) ([]filefindings.Finding, error) {
	return nil, nil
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
