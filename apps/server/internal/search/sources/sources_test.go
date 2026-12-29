package sources_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/apps/server/internal/search/sources"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant  = tenant.NewTenantID(uuid.New())
	testProject = uuid.New().String()
)

type projectKeys struct{}

func (projectKeys) KeysOf(context.Context, tenant.TenantID, []projectvo.ProjectID) (map[string]string, error) {
	return map[string]string{testProject: "payments"}, nil
}

type followedMain struct{}

func (followedMain) FollowedBranchesOf(context.Context, tenant.TenantID, []projectvo.ProjectID) ([]listfindings.ProjectBranch, error) {
	projectID, err := projectvo.ParseProjectID(testProject)
	if err != nil {
		return nil, fmt.Errorf("parse the test project: %w", err)
	}
	branch, err := casefilevo.NewBranch("main")
	if err != nil {
		return nil, fmt.Errorf("parse the test branch: %w", err)
	}
	return []listfindings.ProjectBranch{{ProjectID: projectID, Branch: branch}}, nil
}

type projectFinder struct {
	matches  []searchprojects.Match
	err      error
	tenantID tenant.TenantID
	text     string
	limit    int
}

func (f *projectFinder) FindOrderedByName(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]searchprojects.Match, error) {
	f.tenantID, f.text, f.limit = tenantID, text, limit
	return f.matches, f.err
}

type caseFileFinder struct {
	matches  []searchcasefiles.Match
	err      error
	tenantID tenant.TenantID
	text     string
	limit    int
}

func (f *caseFileFinder) Find(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]searchcasefiles.Match, error) {
	f.tenantID, f.text, f.limit = tenantID, text, limit
	return f.matches, f.err
}

type findingFinder struct {
	matches  []searchfindings.Match
	err      error
	tenantID tenant.TenantID
	text     string
	limit    int
}

func (f *findingFinder) Find(_ context.Context, tenantID tenant.TenantID, _ []listfindings.ProjectBranch, text string, limit int) ([]searchfindings.Match, error) {
	f.tenantID, f.text, f.limit = tenantID, text, limit
	return f.matches, f.err
}

func TestSourcesPanicOnNilHandlers(t *testing.T) {
	assert.Panics(t, func() { sources.NewProjectSource(nil) })
	assert.Panics(t, func() { sources.NewCaseFileSource(nil) })
	assert.Panics(t, func() { sources.NewFindingSource(nil) })
}

func TestProjectSourceShowsTheNameWithTheKeyOfTheProject(t *testing.T) {
	finder := &projectFinder{matches: []searchprojects.Match{{ID: "p-1", Key: "payments", Name: "Payments Service"}}}
	source := sources.NewProjectSource(searchprojects.NewHandler(finder))

	results, err := source.Find(context.Background(), testTenant, "Pay", 4)

	require.NoError(t, err)
	assert.Equal(t, []find.SearchResult{
		{Type: find.KindProject, ID: "p-1", ProjectName: "Payments Service", ProjectKey: "payments"},
	}, results)
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Equal(t, "Pay", finder.text)
	assert.Equal(t, 4, finder.limit)
}

func TestCaseFileSourceGivesTheCommitTheBranchAndTheOutcomeWithoutWritingThem(t *testing.T) {
	finder := &caseFileFinder{matches: []searchcasefiles.Match{
		{ID: "c-1", CommitSHA: "abc123def456", Branch: "main", Outcome: "pass", ProjectID: testProject},
		{ID: "c-2", CommitSHA: "abc", Branch: "dev", Outcome: "", ProjectID: testProject},
	}}
	source := sources.NewCaseFileSource(searchcasefiles.NewHandler(finder, projectKeys{}))

	results, err := source.Find(context.Background(), testTenant, "abc", 4)

	require.NoError(t, err)
	assert.Equal(t, []find.SearchResult{
		{Type: find.KindCaseFile, ID: "c-1", CommitSHA: "abc123def456", Branch: "main", Outcome: "pass", Judged: true, ProjectKey: "payments", CaseFileID: "c-1"},
		{Type: find.KindCaseFile, ID: "c-2", CommitSHA: "abc", Branch: "dev", ProjectKey: "payments", CaseFileID: "c-2"},
	}, results)
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Equal(t, 4, finder.limit)
}

func TestFindingSourceGivesTheRuleAndTheLocationAndNamesTheCaseFileAndTheProject(t *testing.T) {
	finder := &findingFinder{matches: []searchfindings.Match{{ID: "7", RuleID: "NP_NULL_DEREF", FilePath: "src/Bar.java", Line: 25, CaseFileID: "c-1", ProjectID: testProject}}}
	source := sources.NewFindingSource(searchfindings.NewHandler(finder, followedMain{}, projectKeys{}))

	results, err := source.Find(context.Background(), testTenant, "NP", 4)

	require.NoError(t, err)
	assert.Equal(t, []find.SearchResult{
		{Type: find.KindFinding, ID: "7", RuleID: "NP_NULL_DEREF", FilePath: "src/Bar.java", Line: 25, ProjectKey: "payments", CaseFileID: "c-1"},
	}, results)
	assert.Equal(t, testTenant, finder.tenantID)
}

func TestSourcesFailWhenTheirContextFails(t *testing.T) {
	cause := errors.New("database down")
	sources := map[string]find.Source{
		"project":  sources.NewProjectSource(searchprojects.NewHandler(&projectFinder{err: cause})),
		"casefile": sources.NewCaseFileSource(searchcasefiles.NewHandler(&caseFileFinder{err: cause}, projectKeys{})),
		"finding":  sources.NewFindingSource(searchfindings.NewHandler(&findingFinder{err: cause}, followedMain{}, projectKeys{})),
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			_, err := source.Find(context.Background(), testTenant, "core", 3)
			require.ErrorIs(t, err, cause)
		})
	}
}
