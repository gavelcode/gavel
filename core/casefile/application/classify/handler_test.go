package classify_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestHandlerExecuteFirstAnalysisAllNew(t *testing.T) {
	repo := casefiletest.NewBaselines()
	current := []finding.Finding{mustFinding(t, "fp-1"), mustFinding(t, "fp-2")}

	handler := classify.NewHandler(repo)
	cmd := mustCommand(t, uuid.NewString(), "main", current)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Len(t, result.Tracking.NewFindings, 2, "no previous fingerprints means all are new")
	assert.Empty(t, result.Tracking.ExistingFindings)
	assert.Equal(t, 0, result.Tracking.ResolvedCount)
}

func TestHandlerExecuteClassifiesNewExistingResolved(t *testing.T) {
	repo := casefiletest.NewBaselines()
	projectID := valueobjects.NewProjectID(uuid.New())
	seedBaseline(t, repo, projectID, "main", "fp-existing", "fp-resolved")

	current := []finding.Finding{
		mustFinding(t, "fp-new"),
		mustFinding(t, "fp-existing"),
	}

	handler := classify.NewHandler(repo)
	cmd := mustCommand(t, projectID.String(), "main", current)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Len(t, result.Tracking.NewFindings, 1)
	assert.Equal(t, "fp-new", result.Tracking.NewFindings[0].FingerprintID)

	assert.Len(t, result.Tracking.ExistingFindings, 1)
	assert.Equal(t, "fp-existing", result.Tracking.ExistingFindings[0].FingerprintID)

	assert.Equal(t, 1, result.Tracking.ResolvedCount, "fp-resolved present in baseline but absent in current")
}

func TestHandlerExecuteEmptyCurrentFindings(t *testing.T) {
	repo := casefiletest.NewBaselines()
	projectID := valueobjects.NewProjectID(uuid.New())
	seedBaseline(t, repo, projectID, "main", "fp-1")

	handler := classify.NewHandler(repo)
	cmd := mustCommand(t, projectID.String(), "main", nil)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Empty(t, result.Tracking.NewFindings)
	assert.Empty(t, result.Tracking.ExistingFindings)
	assert.Equal(t, 1, result.Tracking.ResolvedCount, "all baseline findings are resolved when current is empty")
}

func TestHandlerExecuteRepositoryErrorPropagated(t *testing.T) {
	repo := casefiletest.NewBaselines()
	repo.FindErr = errors.New("db down")

	handler := classify.NewHandler(repo)
	cmd := mustCommand(t, uuid.NewString(), "main", nil)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
}

func TestHandlerExecuteComparesWithTheGivenBranchOnly(t *testing.T) {
	repo := casefiletest.NewBaselines()
	projectID := valueobjects.NewProjectID(uuid.New())
	seedBaseline(t, repo, projectID, "feature", "fp-on-feature")
	handler := classify.NewHandler(repo)
	cmd := mustCommand(t, projectID.String(), "main", []finding.Finding{mustFinding(t, "fp-on-feature")})

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Len(t, result.Tracking.NewFindings, 1, "only the default branch baseline counts as previous")
	assert.Equal(t, 0, result.Tracking.ResolvedCount)
}

func TestHandlerExecuteIgnoresBaselinesOfOtherTenants(t *testing.T) {
	repo := casefiletest.NewBaselines()
	projectID := valueobjects.NewProjectID(uuid.New())
	seedBaseline(t, repo, projectID, "main", "fp-1")
	handler := classify.NewHandler(repo)
	cmd, err := classify.NewCommand(uuid.NewString(), projectID.String(), "main", []finding.Finding{mustFinding(t, "fp-1")})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Len(t, result.Tracking.NewFindings, 1)
}

func TestHandlerExecuteInvalidTenantIDRejected(t *testing.T) {
	handler := classify.NewHandler(casefiletest.NewBaselines())
	cmd, err := classify.NewCommand("not-a-uuid", uuid.NewString(), "main", nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.Error(t, err)
}

func TestHandlerExecuteInvalidProjectIDRejected(t *testing.T) {
	repo := casefiletest.NewBaselines()
	handler := classify.NewHandler(repo)

	cmd, err := classify.NewCommand(testTenant.String(), "not-a-uuid", "main", nil)
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err, "non-UUID project id is rejected at the domain boundary")
	assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestNewHandlerRejectsNilRepo(t *testing.T) {
	assert.Panics(t, func() { classify.NewHandler(nil) })
}

func mustCommand(t *testing.T, projectID, branch string, findings []finding.Finding) classify.Command {
	t.Helper()
	cmd, err := classify.NewCommand(testTenant.String(), projectID, branch, findings)
	require.NoError(t, err)
	return cmd
}
