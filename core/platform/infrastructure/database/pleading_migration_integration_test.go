package database_test

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingget "github.com/usegavel/gavel/core/pleading/application/get"
	pleadinglist "github.com/usegavel/gavel/core/pleading/application/list"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	"github.com/usegavel/gavel/core/pleading/infrastructure/casefileverdicts"
	pleadingpostgres "github.com/usegavel/gavel/core/pleading/infrastructure/postgres"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const pleadingJudgedRunDatabase = "test_pleading_judged_run_migration"

type storedPleadingBefore struct {
	number       int
	title        string
	petitioner   string
	status       string
	source       string
	target       string
	commit       string
	created      string
	updated      string
	wantAmended  string
	wantTitle    string
	wantPetition string
	wantSource   string
	wantTarget   string
	wantCommit   string
	wantRun      string
	wantStarted  string
}

type keysOfProjects struct{ key string }

func (keys keysOfProjects) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	found := make(map[string]string, len(projectIDs))
	for _, id := range projectIDs {
		found[id.String()] = keys.key
	}
	return found, nil
}

type unusedProjects struct{}

func (unusedProjects) IDOf(context.Context, tenant.TenantID, projectvo.Key) (projectvo.ProjectID, error) {
	return projectvo.ProjectID{}, errors.New("this list is not by key")
}

type noGavelspaces struct{}

func (noGavelspaces) ProjectIDsOf(context.Context, tenant.TenantID, string) ([]projectvo.ProjectID, error) {
	return nil, nil
}

func TestPleadingsFromBeforeKeepTheRunThatJudgedThemAndEveryRowCanBeReadAgain(t *testing.T) {
	ctx := context.Background()
	migrated, provider := migratingDatabase(t, pleadingJudgedRunDatabase)
	_, err := provider.UpTo(ctx, 27)
	require.NoError(t, err)
	tenantID := uuid.MustParse("99999999-0000-0000-0000-000000000001")
	projectID := uuid.MustParse("99999999-0000-0000-0000-0000000000a1")
	insertTenantWithProject(t, migrated.DB, tenantID, projectID, "q")

	runs := []struct {
		commit, branch, started string
		fresh                   bool
		verdict                 any
	}{
		{"judged", "feature", "2026-03-01T10:00:00Z", false, "pass"},
		{"judged", "feature2", "2026-03-01T11:00:00Z", false, "fail"},
		{"judged", "absolute-branch", "2026-03-01T12:00:00Z", true, "pass"},
		{"unjudged", "feature", "2026-03-01T10:00:00Z", false, nil},
		{"onhead", "HEAD", "2026-03-02T10:00:00Z", false, "pass"},
		{"spaced", "main", "2026-03-03T10:00:00Z", false, "pass"},
	}
	for _, run := range runs {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO casefiles (id, project_id, tenant_id, commit_sha, branch, started_at, commit_seen_at, verdict_outcome, is_fresh_evaluation)
			 VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $8)`,
			uuid.New(), projectID, tenantID, run.commit, run.branch, run.started, run.verdict, run.fresh)
		require.NoError(t, err)
	}

	created := "2026-02-01T09:00:00Z"
	cases := []storedPleadingBefore{
		{number: 1, title: "Add login", petitioner: "alice", status: "open", source: "feature", target: "main", commit: "judged", created: created,
			wantTitle: "Add login", wantPetition: "alice", wantSource: "feature", wantTarget: "main", wantCommit: "judged", wantRun: "feature2", wantStarted: "2026-03-01T11:00:00Z"},
		{number: 10, title: "Server clock behind", status: "open", source: "feature", target: "main", commit: "judged", created: created, updated: "2026-01-31T09:00:00Z",
			wantTitle: "Server clock behind", wantSource: "feature", wantTarget: "main", wantCommit: "judged", wantRun: "feature2", wantStarted: "2026-03-01T11:00:00Z", wantAmended: created},
		{number: 11, title: "Amended later", status: "open", source: "feature", target: "main", commit: "judged", created: created, updated: "2026-02-05T09:00:00Z",
			wantTitle: "Amended later", wantSource: "feature", wantTarget: "main", wantCommit: "judged", wantRun: "feature2", wantStarted: "2026-03-01T11:00:00Z", wantAmended: "2026-02-05T09:00:00Z"},
		{number: 2, title: "Nobody judged it", petitioner: "", status: "merged", source: "topic", target: "main", commit: "unjudged-yet", created: created,
			wantTitle: "Nobody judged it", wantSource: "topic", wantTarget: "main", wantCommit: "unjudged-yet", wantRun: "topic", wantStarted: created},
		{number: 3, title: "   ", petitioner: "ali\nce\t", status: "closed", source: "a", target: "b", commit: "judged", created: created,
			wantTitle: "#3", wantPetition: "ali ce", wantSource: "a", wantTarget: "b", wantCommit: "judged", wantRun: "feature2", wantStarted: "2026-03-01T11:00:00Z"},
		{number: 4, title: strings.Repeat("ñ", 600), petitioner: strings.Repeat("p", 300), status: "open", source: "a", target: "b", commit: "x", created: created,
			wantTitle: strings.Repeat("ñ", 500), wantPetition: strings.Repeat("p", 200), wantSource: "a", wantTarget: "b", wantCommit: "x", wantRun: "a", wantStarted: created},
		{number: 5, title: "Detached checkout", status: "open", source: "HEAD", target: " main ", commit: "unjudged-yet", created: created,
			wantTitle: "Detached checkout", wantSource: "unknown", wantTarget: "main", wantCommit: "unjudged-yet", wantRun: "unknown", wantStarted: created},
		{number: 6, title: "Control in the branch", status: "open", source: "fea\nture", target: "main\u200b", commit: "unjudged-yet", created: created,
			wantTitle: "Control in the branch", wantSource: "unknown", wantTarget: "unknown", wantCommit: "unjudged-yet", wantRun: "unknown", wantStarted: created},
		{number: 7, title: "Judged under HEAD", status: "open", source: "feature", target: "main", commit: "onhead", created: created,
			wantTitle: "Judged under HEAD", wantSource: "feature", wantTarget: "main", wantCommit: "onhead", wantRun: "HEAD", wantStarted: "2026-03-02T10:00:00Z"},
		{number: 8, title: "Commit with blanks", status: "open", source: "feature", target: "main", commit: " spaced\t", created: created,
			wantTitle: "Commit with blanks", wantSource: "feature", wantTarget: "main", wantCommit: "spaced", wantRun: "feature", wantStarted: created},
		{number: 9, title: "Zero width in the middle", status: "open", source: "feat\u200bure", target: "main", commit: "unjudged-yet", created: created,
			wantTitle: "Zero width in the middle", wantSource: "unknown", wantTarget: "main", wantCommit: "unjudged-yet", wantRun: "unknown", wantStarted: created},
	}
	for _, each := range cases {
		_, err = migrated.DB.ExecContext(ctx,
			`INSERT INTO pleadings (id, project_id, tenant_id, number, title, petitioner, status, source_branch, target_branch, commit_sha, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			uuid.New(), projectID, tenantID, each.number, each.title, each.petitioner, each.status, each.source, each.target, each.commit, each.created, cmp.Or(each.updated, each.created))
		require.NoError(t, err)
	}

	_, err = provider.UpTo(ctx, 35)
	require.NoError(t, err)

	repository := pleadingpostgres.NewRepository(migrated)
	for _, each := range cases {
		number, numberErr := pleadingvo.NewNumber(each.number)
		require.NoError(t, numberErr)
		found, findErr := repository.FindByNumber(ctx, tenant.NewTenantID(tenantID), projectvo.NewProjectID(projectID), number)
		require.NoError(t, findErr, "pleading %d is read again", each.number)
		assert.Equal(t, each.wantTitle, found.Proposal().Title().String(), "title of %d", each.number)
		assert.Equal(t, each.wantPetition, found.Proposal().Petitioner().String(), "petitioner of %d", each.number)
		assert.Equal(t, each.wantSource, found.Proposal().Source().String(), "source of %d", each.number)
		assert.Equal(t, each.wantTarget, found.Proposal().Target().String(), "target of %d", each.number)
		assert.Equal(t, each.wantCommit, found.Run().Commit().String(), "commit of %d", each.number)
		assert.Equal(t, each.wantRun, found.Run().Branch().String(), "run branch of %d", each.number)
		wantStarted, parseErr := time.Parse(time.RFC3339, each.wantStarted)
		require.NoError(t, parseErr)
		assert.True(t, wantStarted.Equal(found.Run().StartedAt()), "run of %d started at %s, not %s", each.number, found.Run().StartedAt(), each.wantStarted)
		assert.Equal(t, 1, found.Version())
		wantAmended, amendedErr := time.Parse(time.RFC3339, cmp.Or(each.wantAmended, each.created))
		require.NoError(t, amendedErr)
		assert.True(t, wantAmended.Equal(found.AmendedAt()), "pleading %d was amended at %s, not %s", each.number, found.AmendedAt(), wantAmended)
	}

	var columns int
	require.NoError(t, migrated.DB.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.columns WHERE table_name = 'pleadings' AND column_name = 'status'`).Scan(&columns))
	assert.Zero(t, columns, "the state is gone")
	var count int
	require.NoError(t, migrated.DB.QueryRowContext(ctx, `SELECT count(*) FROM pleadings`).Scan(&count))
	assert.Equal(t, len(cases), count, "no pleading was lost, whatever its state was")

	finder := pleadingpostgres.NewPleadingFinder(migrated)
	verdicts := casefileverdicts.New(latestverdicts.NewHandler(casefilepostgres.NewLatestVerdictFinder(migrated)))
	keys := keysOfProjects{key: "q"}
	list, err := pleadinglist.NewHandler(finder, noGavelspaces{}, verdicts, keys, unusedProjects{}).Execute(ctx, mustListQuery(t, tenantID))
	require.NoError(t, err, "no stored pleading makes the list fail")
	assert.Len(t, list.Items, len(cases))
	byNumber := map[int]pleadinglist.PleadingSummary{}
	for _, item := range list.Items {
		byNumber[item.Number] = item
	}
	require.NotNil(t, byNumber[1].GateResult)
	assert.False(t, byNumber[1].GateResult.Passed, "the latest judged run of the commit, not the absolute one, said fail")
	assert.NotEmpty(t, byNumber[1].CaseFileID)
	assert.Nil(t, byNumber[2].GateResult, "a pleading nobody judged is pending")
	assert.Nil(t, byNumber[5].GateResult)

	for _, item := range list.Items {
		id, idErr := pleadingvo.ParsePleadingID(item.ID)
		require.NoError(t, idErr)
		query, queryErr := pleadingget.NewQuery(tenantID.String(), id.String())
		require.NoError(t, queryErr)
		_, getErr := pleadingget.NewHandler(finder, verdicts, keys).Execute(ctx, query)
		require.NoError(t, getErr, "the detail of pleading %d answers", item.Number)
	}
}

func mustListQuery(t *testing.T, tenantID uuid.UUID) pleadinglist.Query {
	t.Helper()
	query, err := pleadinglist.NewQuery(tenantID.String(), "", "", 100, 0)
	require.NoError(t, err)
	return query
}
