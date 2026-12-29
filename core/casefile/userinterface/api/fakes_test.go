package api_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	casefileget "github.com/usegavel/gavel/core/casefile/application/get"
	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	errFake     = errors.New("fake error")
	errNotFound = failure.New("not found", failure.NotFound)
)

type fakeListFinder struct {
	items   []casefilelist.CaseFileSummary
	total   int
	err     error
	filters casefilelist.Filters
}

func (f *fakeListFinder) List(_ context.Context, _ tenant.TenantID, filters casefilelist.Filters, _, _ int) ([]casefilelist.CaseFileSummary, int, error) {
	f.filters = filters
	return f.items, f.total, f.err
}

type fakeGetFinder struct {
	detail *casefileget.CaseFileDetail
	err    error
}

func (f *fakeGetFinder) GetByID(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID) (*casefileget.CaseFileDetail, error) {
	return f.detail, f.err
}

type fakeFindingFinder struct {
	items   []findinglist.FindingView
	total   int
	err     error
	filters findinglist.Filters
}

func (f *fakeFindingFinder) List(_ context.Context, _ tenant.TenantID, filters findinglist.Filters, _, _ int) ([]findinglist.FindingView, int, error) {
	f.filters = filters
	return f.items, f.total, f.err
}

type fakeProjectIDs struct {
	id  string
	err error
}

func (f *fakeProjectIDs) IDOf(_ context.Context, _ tenant.TenantID, _ projectvo.Key) (projectvo.ProjectID, error) {
	if f.id == "" {
		return projectvo.ProjectID{}, f.err
	}
	id, err := projectvo.ParseProjectID(f.id)
	if err != nil {
		return projectvo.ProjectID{}, fmt.Errorf("fake project id: %w", err)
	}
	return id, f.err
}

func testCaseFileSummary() casefilelist.CaseFileSummary {
	cov := 85.5
	return casefilelist.CaseFileSummary{
		ID:               "22222222-2222-2222-2222-222222222222",
		ProjectID:        "11111111-1111-1111-1111-111111111111",
		CommitSHA:        "abc123",
		Branch:           "main",
		StartedAt:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		VerdictOutcome:   "pass",
		TotalFindings:    countedFindings(10),
		NewFindings:      2,
		ExistingFindings: 8,
		ResolvedFindings: 3,
		CoveragePercent:  &cov,
		CreatedAt:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func testCaseFileDetail() *casefileget.CaseFileDetail {
	cov := 85.5
	return &casefileget.CaseFileDetail{
		ID:               "22222222-2222-2222-2222-222222222222",
		ProjectID:        "11111111-1111-1111-1111-111111111111",
		CommitSHA:        "abc123",
		Branch:           "main",
		StartedAt:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		VerdictOutcome:   "pass",
		TotalFindings:    countedFindings(10),
		NewFindings:      2,
		ExistingFindings: 8,
		ResolvedFindings: 3,
		CoveragePercent:  &cov,
		CreatedAt:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Evidences: []casefileget.EvidenceSummary{
			{ID: "33333333-3333-3333-3333-333333333333", Subtype: "code_quality", Source: "golangci-lint"},
		},
		Rulings: []casefileget.RulingView{
			{Subtype: "code_quality", Passed: true, Detail: "0 findings", State: "passed"},
		},
	}
}

func testFindingView() findinglist.FindingView {
	return findinglist.FindingView{
		Tool:          "golangci-lint",
		RuleID:        "errcheck",
		Severity:      "warning",
		FilePath:      "main.go",
		Line:          10,
		Message:       "unchecked error",
		FingerprintID: "fp1",
		Status:        "new",
		Source:        "golangci-lint",
		CommitSHA:     "abc123",
		Branch:        "master",
		ProjectKey:    "core",
		CaseFileID:    "22222222-2222-2222-2222-222222222222",
	}
}

type fakeGavelspaceProjects struct{}

func (fakeGavelspaceProjects) ProjectIDsOf(_ context.Context, _ tenant.TenantID, _ string) ([]projectvo.ProjectID, error) {
	return []projectvo.ProjectID{projectvo.NewProjectID(uuid.MustParse("11111111-1111-1111-1111-111111111111"))}, nil
}

type fakeProjectKeys struct{}

func (fakeProjectKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	keys := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		keys[id.String()] = "payments-api"
	}
	return keys, nil
}

type fakeFollowedBranches struct{}

func (fakeFollowedBranches) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, _ []projectvo.ProjectID) ([]findinglist.ProjectBranch, error) {
	branch, err := casefilevo.NewBranch("main")
	if err != nil {
		return nil, fmt.Errorf("main branch: %w", err)
	}
	return []findinglist.ProjectBranch{{ProjectID: projectvo.NewProjectID(uuid.MustParse("11111111-1111-1111-1111-111111111111")), Branch: branch}}, nil
}

type fakeHistoryFinder struct {
	days   []time.Time
	err    error
	former map[int][]string
}

func (f *fakeHistoryFinder) TotalsByDay(_ context.Context, _ tenant.TenantID, _ []findinglist.ProjectBranch, days []time.Time) ([]findingshistory.Day, error) {
	f.days = days
	items := make([]findingshistory.Day, 0, len(days))
	for index, day := range days {
		items = append(items, findingshistory.Day{Date: day, TotalFindings: countedFindings(index + 1), FormerBranches: f.former[index]})
	}
	return items, f.err
}

func countedFindings(count int) *int { return &count }
