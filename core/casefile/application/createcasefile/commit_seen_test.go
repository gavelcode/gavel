package createcasefile_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func open(t *testing.T, handler *createcasefile.Handler, projectID projectvo.ProjectID, commit, branch string, startedAt time.Time) string {
	t.Helper()
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), projectID.String(), commit, branch, startedAt)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return result.CaseFileID
}

func stored(t *testing.T, caseFiles *casefilememory.CaseFileRepository, id string) casefileagg.CaseFile {
	t.Helper()
	parsed, err := casefilevo.ParseCaseFileID(id)
	require.NoError(t, err)
	found, err := caseFiles.FindByID(context.Background(), testTenantExternal, parsed)
	require.NoError(t, err)
	return found
}

func TestTheFirstRunOfACommitSawItWhenItStarted(t *testing.T) {
	caseFiles, policies := setup(t)
	projectID := seededProjectID(t, policies)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})

	first := stored(t, caseFiles, open(t, handler, projectID, "abc123", "main", testTime))

	assert.Equal(t, testTime, first.CommitSeenAt())
	assert.Equal(t, testTime, first.StartedAt())
}

func TestARunOfACommitAnalysedAgainKeepsWhenTheCommitWasFirstSeen(t *testing.T) {
	caseFiles, policies := setup(t)
	projectID := seededProjectID(t, policies)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	open(t, handler, projectID, "abc123", "main", testTime)
	open(t, handler, projectID, "def456", "main", testTime.Add(time.Hour))

	again := stored(t, caseFiles, open(t, handler, projectID, "abc123", "main", testTime.Add(48*time.Hour)))

	assert.Equal(t, testTime, again.CommitSeenAt())
	assert.Equal(t, testTime.Add(48*time.Hour), again.StartedAt())
}

func TestTheSameCommitOnAnotherBranchOrProjectIsAnotherCommit(t *testing.T) {
	caseFiles, policies := setup(t)
	projectID := seededProjectID(t, policies)
	otherProject := seededProjectID(t, policies)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	open(t, handler, projectID, "abc123", "main", testTime)

	onAnotherBranch := stored(t, caseFiles, open(t, handler, projectID, "abc123", "feature", testTime.Add(time.Hour)))
	inAnotherProject := stored(t, caseFiles, open(t, handler, otherProject, "abc123", "main", testTime.Add(2*time.Hour)))

	assert.Equal(t, testTime.Add(time.Hour), onAnotherBranch.CommitSeenAt())
	assert.Equal(t, testTime.Add(2*time.Hour), inAnotherProject.CommitSeenAt())
}

type unreadableCommits struct {
	*casefilememory.CaseFileRepository
	saved int
}

func (r *unreadableCommits) CommitSeenAt(context.Context, tenant.TenantID, projectvo.ProjectID, casefilevo.CommitSHA, casefilevo.Branch) (time.Time, bool, error) {
	return time.Time{}, false, errors.New("the runs cannot be read")
}

func (r *unreadableCommits) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	r.saved++
	if err := r.CaseFileRepository.Save(ctx, caseFile); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	return nil
}

func TestARunIsNotOpenedWhenItsCommitWasSeenCannotBeRead(t *testing.T) {
	caseFiles := &unreadableCommits{CaseFileRepository: casefilememory.NewCaseFileRepository()}
	policies := newFakePolicies()
	projectID := seededProjectID(t, policies)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), projectID.String(), "abc123", "main", testTime)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the runs cannot be read")
	assert.Zero(t, caseFiles.saved)
}
