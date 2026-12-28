package api_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	errFake     = errors.New("fake error")
	errNotFound = failure.New("not found", failure.NotFound)
)

type fakeListFinder struct {
	items []pleadinglist.PleadingSummary
	total int
	err   error
	gate  *pleadinglist.GateResult
}

func (f *fakeListFinder) ListByProject(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ []projectvo.ProjectID, _, _ int) ([]pleadinglist.PleadingSummary, int, error) {
	return f.items, f.total, f.err
}

func (f *fakeListFinder) ProjectIDsOf(_ context.Context, _ tenant.TenantID, _ string) ([]projectvo.ProjectID, error) {
	return []projectvo.ProjectID{projectvo.NewProjectID(uuid.MustParse("11111111-1111-1111-1111-111111111111"))}, nil
}

func (f *fakeListFinder) VerdictsOf(_ context.Context, _ tenant.TenantID, commits []pleadinglist.ProjectCommit) (map[pleadinglist.ProjectCommit]pleadinglist.GateResult, error) {
	gates := make(map[pleadinglist.ProjectCommit]pleadinglist.GateResult)
	if f.gate == nil {
		return gates, nil
	}
	for _, commit := range commits {
		gates[commit] = *f.gate
	}
	return gates, nil
}

func (f *fakeListFinder) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	return keysOf(projectIDs), nil
}

func keysOf(projectIDs []projectvo.ProjectID) map[string]string {
	keys := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		keys[id.String()] = "core"
	}
	return keys
}

type fakeKeys struct{}

func (fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	return keysOf(projectIDs), nil
}

type judgedRuns struct {
	judged bool
}

func (runs judgedRuns) JudgedRunOf(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, commit pleadingvo.Commit, branch pleadingvo.RunBranch) (pleadingvo.JudgedRun, bool, error) {
	if !runs.judged {
		return pleadingvo.JudgedRun{}, false, nil
	}
	run, err := pleadingvo.NewJudgedRun(commit, branch, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return pleadingvo.JudgedRun{}, false, fmt.Errorf("build the run: %w", err)
	}
	return run, true, nil
}

type fakeGetFinder struct {
	detail *pleadingget.PleadingDetail
	err    error
	gate   *pleadingget.GateResult
}

func (f *fakeGetFinder) VerdictOf(_ context.Context, _ tenant.TenantID, _, _, _ string) (*pleadingget.GateResult, error) {
	return f.gate, nil
}

func (f *fakeGetFinder) GetByID(_ context.Context, _ tenant.TenantID, _ pleadingvo.PleadingID) (*pleadingget.PleadingDetail, error) {
	return f.detail, f.err
}

type fakeProjectIDs struct {
	id  string
	err error
}

func (f *fakeProjectIDs) IDOf(_ context.Context, _ tenant.TenantID, _ projectvo.Key) (projectvo.ProjectID, error) {
	if f.err != nil {
		return projectvo.ProjectID{}, f.err
	}
	if f.id == "" {
		return projectvo.ProjectID{}, nil
	}
	return projectvo.NewProjectID(uuid.MustParse(f.id)), nil
}

func testPleadingSummary() pleadinglist.PleadingSummary {
	return pleadinglist.PleadingSummary{
		ID:           "44444444-4444-4444-4444-444444444444",
		ProjectID:    "11111111-1111-1111-1111-111111111111",
		Number:       42,
		Title:        "Add login feature",
		Petitioner:   "dev@example.com",
		SourceBranch: "feat/login",
		TargetBranch: "main",
		CommitSHA:    "abc123",
		RunBranch:    "feat/login",
		FiledAt:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		AmendedAt:    time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}
}

func testPleadingDetail() *pleadingget.PleadingDetail {
	return &pleadingget.PleadingDetail{
		ID:           "44444444-4444-4444-4444-444444444444",
		ProjectID:    "11111111-1111-1111-1111-111111111111",
		Number:       42,
		Title:        "Add login feature",
		Petitioner:   "dev@example.com",
		SourceBranch: "feat/login",
		TargetBranch: "main",
		CommitSHA:    "abc123",
		RunBranch:    "feat/login",
		CaseFileID:   "55555555-5555-5555-5555-555555555555",
		FiledAt:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		AmendedAt:    time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}
}

const testProjectID = "11111111-1111-1111-1111-111111111111"

const testTenant = "22222222-2222-2222-2222-222222222222"

func authContext() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{TenantID: testTenant})
}

func testGate() *pleadingget.GateResult {
	return &pleadingget.GateResult{
		Passed:     true,
		CaseFileID: "55555555-5555-5555-5555-555555555555",
		Conditions: []pleadingget.GateCondition{
			{Subject: "coverage", Name: "coverage", Operator: "at_least", MeasuredText: "80.0%", LimitText: "70.0%", State: "passed"},
		},
	}
}
