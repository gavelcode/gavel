package search_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/searchcasefiles"
	"github.com/usegavel/gavel/core/casefile/application/searchfindings"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/searchprojects"
	"github.com/usegavel/gavel/core/supporting/application/search"
	searchinfra "github.com/usegavel/gavel/core/supporting/infrastructure/search"
)

var testTenant = uuid.NewString()

type projectFinder struct {
	matches  []searchprojects.Match
	err      error
	tenantID tenant.TenantID
	text     string
	limit    int
}

func (f *projectFinder) Find(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]searchprojects.Match, error) {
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

func (f *findingFinder) Find(_ context.Context, tenantID tenant.TenantID, text string, limit int) ([]searchfindings.Match, error) {
	f.tenantID, f.text, f.limit = tenantID, text, limit
	return f.matches, f.err
}

func TestSourcesPanicOnNilHandlers(t *testing.T) {
	assert.Panics(t, func() { searchinfra.NewProjectSource(nil) })
	assert.Panics(t, func() { searchinfra.NewCaseFileSource(nil) })
	assert.Panics(t, func() { searchinfra.NewFindingSource(nil) })
}

func TestProjectSourceShowsTheNameWithTheKeyAndLinksToTheProject(t *testing.T) {
	finder := &projectFinder{matches: []searchprojects.Match{{ID: "p-1", Key: "payments", Name: "Payments Service"}}}
	source := searchinfra.NewProjectSource(searchprojects.NewHandler(finder))

	results, err := source.Find(context.Background(), testTenant, "Pay", 4)

	require.NoError(t, err)
	assert.Equal(t, []search.SearchResult{
		{Type: "project", ID: "p-1", Title: "Payments Service", Subtitle: "payments", URL: "/projects/payments"},
	}, results)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, "Pay", finder.text)
	assert.Equal(t, 4, finder.limit)
}

func TestCaseFileSourceShowsTheShortCommitWithTheBranchAndTheOutcome(t *testing.T) {
	finder := &caseFileFinder{matches: []searchcasefiles.Match{
		{ID: "c-1", CommitSHA: "abc123def456", Branch: "main", Outcome: "pass"},
		{ID: "c-2", CommitSHA: "abc", Branch: "dev", Outcome: ""},
	}}
	source := searchinfra.NewCaseFileSource(searchcasefiles.NewHandler(finder))

	results, err := source.Find(context.Background(), testTenant, "abc", 4)

	require.NoError(t, err)
	assert.Equal(t, []search.SearchResult{
		{Type: "casefile", ID: "c-1", Title: "abc123d", Subtitle: "main · pass", URL: "/casefiles/c-1"},
		{Type: "casefile", ID: "c-2", Title: "abc", Subtitle: "dev · pending", URL: "/casefiles/c-2"},
	}, results)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, 4, finder.limit)
}

func TestFindingSourceShowsTheRuleWithTheLocationAndLinksToTheCaseFile(t *testing.T) {
	finder := &findingFinder{matches: []searchfindings.Match{{ID: "7", RuleID: "NP_NULL_DEREF", FilePath: "src/Bar.java", Line: 25, CaseFileID: "c-1"}}}
	source := searchinfra.NewFindingSource(searchfindings.NewHandler(finder))

	results, err := source.Find(context.Background(), testTenant, "NP", 4)

	require.NoError(t, err)
	assert.Equal(t, []search.SearchResult{
		{Type: "finding", ID: "7", Title: "NP_NULL_DEREF", Subtitle: "src/Bar.java:25", URL: "/casefiles/c-1"},
	}, results)
	assert.Equal(t, testTenant, finder.tenantID.String())
}

func TestSourcesFailWhenTheirContextFails(t *testing.T) {
	cause := errors.New("database down")
	sources := map[string]search.Source{
		"project":  searchinfra.NewProjectSource(searchprojects.NewHandler(&projectFinder{err: cause})),
		"casefile": searchinfra.NewCaseFileSource(searchcasefiles.NewHandler(&caseFileFinder{err: cause})),
		"finding":  searchinfra.NewFindingSource(searchfindings.NewHandler(&findingFinder{err: cause})),
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			_, err := source.Find(context.Background(), testTenant, "core", 3)
			require.ErrorIs(t, err, cause)
		})
	}
}

func TestSourcesRejectATenantThatIsNotAnId(t *testing.T) {
	source := searchinfra.NewProjectSource(searchprojects.NewHandler(&projectFinder{}))

	_, err := source.Find(context.Background(), "not-a-tenant", "core", 3)

	require.Error(t, err)
}
