package createcasefile_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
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

type deletion struct {
	tenantID  tenant.TenantID
	projectID projectvo.ProjectID
	deadline  casefilevo.AbandonmentDeadline
}

type recordingCaseFiles struct {
	*casefilememory.CaseFileRepository
	calls     []string
	deletions []deletion
	deleteErr error
}

func (r *recordingCaseFiles) Save(ctx context.Context, caseFile casefileagg.CaseFile) error {
	r.calls = append(r.calls, "save")
	if err := r.CaseFileRepository.Save(ctx, caseFile); err != nil {
		return fmt.Errorf("save case file: %w", err)
	}
	return nil
}

func (r *recordingCaseFiles) DeleteAbandonedRuns(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID, deadline casefilevo.AbandonmentDeadline) error {
	r.calls = append(r.calls, "delete")
	r.deletions = append(r.deletions, deletion{tenantID: tenantID, projectID: projectID, deadline: deadline})
	if r.deleteErr != nil {
		return r.deleteErr
	}
	if err := r.CaseFileRepository.DeleteAbandonedRuns(ctx, tenantID, projectID, deadline); err != nil {
		return fmt.Errorf("delete abandoned runs: %w", err)
	}
	return nil
}

func recordingSetup(t *testing.T) (*recordingCaseFiles, *fakePolicies) {
	t.Helper()
	caseFiles, policies := setup(t)
	return &recordingCaseFiles{CaseFileRepository: caseFiles}, policies
}

func openCommand(t *testing.T, projectID projectvo.ProjectID) createcasefile.Command {
	t.Helper()
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), projectID.String(), "abc123", "main", testTime)
	require.NoError(t, err)
	return cmd
}

func TestExecuteDeletesTheAbandonedRunsAfterSavingTheNewOne(t *testing.T) {
	caseFiles, policies := recordingSetup(t)
	projectID := seededProjectID(t, policies)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	before := time.Now().UTC()

	_, err := handler.Execute(context.Background(), openCommand(t, projectID))

	require.NoError(t, err)
	after := time.Now().UTC()
	assert.Equal(t, []string{"save", "delete"}, caseFiles.calls)
	require.Len(t, caseFiles.deletions, 1)
	deleted := caseFiles.deletions[0]
	assert.True(t, deleted.tenantID.Equal(testTenantExternal))
	assert.True(t, deleted.projectID.Equal(projectID))
	assert.False(t, deleted.deadline.OpenedUntil().Before(before.Add(-casefilevo.AbandonedAfter)))
	assert.False(t, deleted.deadline.OpenedUntil().After(after.Add(-casefilevo.AbandonedAfter)))
}

func TestExecuteAnswersAsUsualWhenTheDeletionFails(t *testing.T) {
	caseFiles, policies := recordingSetup(t)
	caseFiles.deleteErr = errors.New("database is busy")
	var logged bytes.Buffer
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{}, createcasefile.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))

	result, err := handler.Execute(context.Background(), openCommand(t, seededProjectID(t, policies)))

	require.NoError(t, err)
	assert.NotEmpty(t, result.CaseFileID)
	assert.Len(t, result.Events, 1)
	assert.Contains(t, logged.String(), "level=WARN")
	assert.Contains(t, logged.String(), "database is busy")
}

func TestExecuteDoesNotDeleteWhenTheRunIsNotOpened(t *testing.T) {
	caseFiles, policies := recordingSetup(t)
	handler := createcasefile.NewHandler(caseFiles, policies, casefilememory.LocalRegistry{})
	cmd, err := createcasefile.NewCommand(testTenantExternal.String(), seededProjectID(t, policies).String(), "abc123", "main", testTime)
	require.NoError(t, err)
	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	caseFiles.calls = nil
	policies.err = errors.New("policy source down")

	_, err = handler.Execute(context.Background(), cmd)

	require.Error(t, err)
	assert.Empty(t, caseFiles.calls)
}
