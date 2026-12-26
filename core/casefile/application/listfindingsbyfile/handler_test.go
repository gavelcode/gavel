package listfindingsbyfile_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	views []listfindings.FindingView
	err   error
	asked [3]string
}

func (f *fakeFinder) ListByFile(_ context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, filePath string) ([]listfindings.FindingView, error) {
	f.asked = [3]string{tenantID.String(), caseFileID.String(), filePath}
	return f.views, f.err
}

type fakeKeys struct {
	keys  map[string]string
	err   error
	calls [][]projectvo.ProjectID
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	f.calls = append(f.calls, projectIDs)
	return f.keys, f.err
}

const (
	projectOne  = "33333333-3333-3333-3333-333333333331"
	projectTwo  = "33333333-3333-3333-3333-333333333332"
	projectGone = "33333333-3333-3333-3333-333333333339"
)

func projectIDOf(t *testing.T, raw string) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(raw)
	require.NoError(t, err)
	return id
}

var caseFileID = uuid.NewString()

func execute(t *testing.T, handler *listfindingsbyfile.Handler, tenantID, caseFileID, filePath string) (listfindingsbyfile.Result, error) {
	t.Helper()
	query, err := listfindingsbyfile.NewQuery(tenantID, caseFileID, filePath)
	require.NoError(t, err)
	result, err := handler.Execute(context.Background(), query)
	if err != nil {
		return listfindingsbyfile.Result{}, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestNewQueryRejectsAnEmptyTenant(t *testing.T) {
	_, err := listfindingsbyfile.NewQuery(" ", caseFileID, "f")

	require.ErrorIs(t, err, listfindingsbyfile.ErrInvalidQuery)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { listfindingsbyfile.NewHandler(nil, &fakeKeys{}) })
	assert.Panics(t, func() { listfindingsbyfile.NewHandler(&fakeFinder{}, nil) })
}

func TestListByFileNamesTheProjectsWithOneQuery(t *testing.T) {
	finder := &fakeFinder{views: []listfindings.FindingView{
		{FingerprintID: "a", ProjectID: projectOne},
		{FingerprintID: "b", ProjectID: projectOne},
	}}
	keys := &fakeKeys{keys: map[string]string{projectOne: "core"}}

	result, err := execute(t, listfindingsbyfile.NewHandler(finder, keys), testTenant, caseFileID, "src/a.go")

	require.NoError(t, err)
	assert.Equal(t, [3]string{testTenant, caseFileID, "src/a.go"}, finder.asked)
	assert.Equal(t, [][]projectvo.ProjectID{{projectIDOf(t, projectOne)}}, keys.calls)
	require.Len(t, result.Findings, 2)
	assert.Equal(t, "core", result.Findings[0].ProjectKey)
	assert.Equal(t, "core", result.Findings[1].ProjectKey)
}

func TestListByFileDoesNotAskForKeysWithoutFindings(t *testing.T) {
	keys := &fakeKeys{}

	result, err := execute(t, listfindingsbyfile.NewHandler(&fakeFinder{}, keys), testTenant, caseFileID, "src/a.go")

	require.NoError(t, err)
	assert.Empty(t, result.Findings)
	assert.Empty(t, keys.calls)
}

func TestListByFilePropagatesFailures(t *testing.T) {
	boom := errors.New("down")

	_, err := execute(t, listfindingsbyfile.NewHandler(&fakeFinder{err: boom}, &fakeKeys{}), testTenant, caseFileID, "f")
	require.ErrorIs(t, err, boom)

	failing := &fakeFinder{views: []listfindings.FindingView{{ProjectID: projectOne}}}
	_, err = execute(t, listfindingsbyfile.NewHandler(failing, &fakeKeys{err: boom}), testTenant, caseFileID, "f")
	require.ErrorIs(t, err, boom)
}
