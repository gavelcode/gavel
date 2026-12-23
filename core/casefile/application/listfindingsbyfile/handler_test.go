package listfindingsbyfile_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/application/listfindingsbyfile"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	views []listfindings.FindingView
	err   error
	asked [3]string
}

func (f *fakeFinder) ListByFile(_ context.Context, tenantID, caseFileID, filePath string) ([]listfindings.FindingView, error) {
	f.asked = [3]string{tenantID, caseFileID, filePath}
	return f.views, f.err
}

type fakeKeys struct {
	keys  map[string]string
	err   error
	calls [][]string
}

func (f *fakeKeys) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []string) (map[string]string, error) {
	f.calls = append(f.calls, projectIDs)
	return f.keys, f.err
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { listfindingsbyfile.NewHandler(nil, &fakeKeys{}) })
	assert.Panics(t, func() { listfindingsbyfile.NewHandler(&fakeFinder{}, nil) })
}

func TestListByFileNamesTheProjectsWithOneQuery(t *testing.T) {
	finder := &fakeFinder{views: []listfindings.FindingView{
		{FingerprintID: "a", ProjectID: "p-1"},
		{FingerprintID: "b", ProjectID: "p-1"},
	}}
	keys := &fakeKeys{keys: map[string]string{"p-1": "core"}}

	views, err := listfindingsbyfile.NewHandler(finder, keys).ListByFile(context.Background(), testTenant, "cf-1", "src/a.go")

	require.NoError(t, err)
	assert.Equal(t, [3]string{testTenant, "cf-1", "src/a.go"}, finder.asked)
	assert.Equal(t, [][]string{{"p-1"}}, keys.calls)
	require.Len(t, views, 2)
	assert.Equal(t, "core", views[0].ProjectKey)
	assert.Equal(t, "core", views[1].ProjectKey)
}

func TestListByFileDoesNotAskForKeysWithoutFindings(t *testing.T) {
	keys := &fakeKeys{}

	views, err := listfindingsbyfile.NewHandler(&fakeFinder{}, keys).ListByFile(context.Background(), testTenant, "cf-1", "src/a.go")

	require.NoError(t, err)
	assert.Empty(t, views)
	assert.Empty(t, keys.calls)
}

func TestListByFilePropagatesFailures(t *testing.T) {
	boom := errors.New("down")

	_, err := listfindingsbyfile.NewHandler(&fakeFinder{err: boom}, &fakeKeys{}).ListByFile(context.Background(), testTenant, "cf-1", "f")
	require.ErrorIs(t, err, boom)

	failing := &fakeFinder{views: []listfindings.FindingView{{ProjectID: "p-1"}}}
	_, err = listfindingsbyfile.NewHandler(failing, &fakeKeys{err: boom}).ListByFile(context.Background(), testTenant, "cf-1", "f")
	require.ErrorIs(t, err, boom)

	_, err = listfindingsbyfile.NewHandler(failing, &fakeKeys{}).ListByFile(context.Background(), "not-a-tenant", "cf-1", "f")
	require.Error(t, err)
}
