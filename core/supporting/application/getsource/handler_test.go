package getsource_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/filecoverage"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
	"github.com/usegavel/gavel/core/supporting/application/getsource"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

const (
	testTenant   = "22222222-2222-2222-2222-222222222222"
	testCaseFile = "33333333-3333-3333-3333-333333333333"
)

type fakeProjects struct {
	id  string
	err error
	got string
}

func (f *fakeProjects) IDOf(_ context.Context, _ tenant.TenantID, key string) (string, error) {
	f.got = key
	return f.id, f.err
}

type fakeBlobs struct {
	content     []byte
	contentType string
	err         error
	asked       []string
}

func (f *fakeBlobs) Fetch(_ context.Context, projectID, commit, path string) ([]byte, string, error) {
	f.asked = []string{projectID, commit, path}
	return f.content, f.contentType, f.err
}

func (f *fakeBlobs) Save(context.Context, string, string, string, []byte, string) error { return nil }

type fakeCoverage struct {
	result *filecoverage.Coverage
	err    error
	tenant tenant.TenantID
}

func (f *fakeCoverage) Fetch(_ context.Context, tenantID tenant.TenantID, _ uuid.UUID, _ string) (*filecoverage.Coverage, error) {
	f.tenant = tenantID
	return f.result, f.err
}

type fakeFindings struct {
	items []filefindings.Finding
	err   error
}

func (f *fakeFindings) Fetch(context.Context, tenant.TenantID, uuid.UUID, string) ([]filefindings.Finding, error) {
	return f.items, f.err
}

type rig struct {
	projects *fakeProjects
	blobs    *fakeBlobs
	coverage *fakeCoverage
	findings *fakeFindings
}

func newRig() rig {
	return rig{
		projects: &fakeProjects{id: "p-1"},
		blobs:    &fakeBlobs{content: []byte("package main\n")},
		coverage: &fakeCoverage{},
		findings: &fakeFindings{},
	}
}

func (world rig) handler() *getsource.Handler {
	return getsource.NewHandler(world.projects, world.blobs, world.coverage, world.findings)
}

func query(t *testing.T, caseFile string) getsource.Query {
	t.Helper()
	q, err := getsource.NewQuery(testTenant, "core", "abc123", "main.go", caseFile)
	require.NoError(t, err)
	return q
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	world := newRig()
	assert.Panics(t, func() { getsource.NewHandler(nil, world.blobs, world.coverage, world.findings) })
	assert.Panics(t, func() { getsource.NewHandler(world.projects, nil, world.coverage, world.findings) })
	assert.Panics(t, func() { getsource.NewHandler(world.projects, world.blobs, nil, world.findings) })
	assert.Panics(t, func() { getsource.NewHandler(world.projects, world.blobs, world.coverage, nil) })
}

func TestNewQueryRefusesWhatCannotBeAsked(t *testing.T) {
	cases := []struct {
		name                                string
		tenant, key, commit, path, caseFile string
		is                                  error
		contains                            string
	}{
		{name: "blank commit", tenant: testTenant, key: "core", commit: " ", path: "a.go", is: getsource.ErrCommitAndPathRequired},
		{name: "blank path", tenant: testTenant, key: "core", commit: "c", path: "  ", is: getsource.ErrCommitAndPathRequired},
		{name: "unsafe path", tenant: testTenant, key: "core", commit: "c", path: "../a.go", is: sourcefile.ErrUnsafePath},
		{name: "tenant not an id", tenant: "nope", key: "core", commit: "c", path: "a.go", is: getsource.ErrInvalidQuery, contains: "tenant id"},
		{name: "blank project key", tenant: testTenant, key: " ", commit: "c", path: "a.go", is: getsource.ErrInvalidQuery, contains: "project key"},
		{name: "case file not an id", tenant: testTenant, key: "core", commit: "c", path: "a.go", caseFile: "nope", is: getsource.ErrInvalidQuery, contains: "case file id"},
	}
	for _, tcase := range cases {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := getsource.NewQuery(tcase.tenant, tcase.key, tcase.commit, tcase.path, tcase.caseFile)

			require.ErrorIs(t, err, tcase.is)
			assert.Equal(t, failure.Validation, failure.Of(err))
			if tcase.contains != "" {
				assert.ErrorContains(t, err, tcase.contains)
			}
		})
	}
}

func TestExecuteWithoutCaseFileReturnsTheBlobAndNothingElse(t *testing.T) {
	world := newRig()

	view, err := world.handler().Execute(context.Background(), query(t, ""))

	require.NoError(t, err)
	assert.Equal(t, []byte("package main\n"), view.Content)
	assert.Equal(t, "text/plain; charset=utf-8", view.ContentType)
	assert.False(t, view.WithContext)
	assert.Equal(t, []string{"p-1", "abc123", "main.go"}, world.blobs.asked)
	assert.Equal(t, "core", world.projects.got)
}

func TestExecuteNeverHandsOutTheStoredType(t *testing.T) {
	world := newRig()
	world.blobs.contentType = "text/html; charset=utf-8"

	view, err := world.handler().Execute(context.Background(), query(t, ""))

	require.NoError(t, err)
	assert.Equal(t, "text/plain; charset=utf-8", view.ContentType)
}

func TestExecuteFallsBackToTheContentTypeOfThePath(t *testing.T) {
	world := newRig()

	view, err := world.handler().Execute(context.Background(), query(t, ""))

	require.NoError(t, err)
	assert.Equal(t, "text/plain; charset=utf-8", view.ContentType)
}

func TestExecuteWithCaseFileAddsCoverageAndFindings(t *testing.T) {
	world := newRig()
	world.coverage.result = &filecoverage.Coverage{Covered: []int{1}, Uncovered: []int{2}}
	world.findings.items = []filefindings.Finding{{Tool: "golint"}}

	view, err := world.handler().Execute(context.Background(), query(t, testCaseFile))

	require.NoError(t, err)
	assert.True(t, view.WithContext)
	assert.Equal(t, world.coverage.result, view.Coverage)
	assert.Equal(t, world.findings.items, view.Findings)
	assert.Equal(t, testTenant, world.coverage.tenant.String())
}

func TestExecuteWithCaseFileWithoutCoverageLeavesItNil(t *testing.T) {
	world := newRig()

	view, err := world.handler().Execute(context.Background(), query(t, testCaseFile))

	require.NoError(t, err)
	assert.Nil(t, view.Coverage)
	assert.Empty(t, view.Findings)
}

func TestExecuteSaysTheProjectIsUnknown(t *testing.T) {
	world := newRig()
	world.projects.err = failure.New("not found", failure.NotFound)

	_, err := world.handler().Execute(context.Background(), query(t, ""))

	require.ErrorIs(t, err, sourcefile.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteSaysTheSourceIsUnknown(t *testing.T) {
	world := newRig()
	world.blobs.err = failure.New("blob not found", failure.NotFound)

	_, err := world.handler().Execute(context.Background(), query(t, ""))

	require.ErrorIs(t, err, sourcefile.ErrSourceNotFound)
}

func TestExecuteKeepsTheCauseOfWhatFails(t *testing.T) {
	cause := errors.New("down")
	cases := map[string]func(rig){
		"project":  func(world rig) { world.projects.err = cause },
		"blob":     func(world rig) { world.blobs.err = cause },
		"coverage": func(world rig) { world.coverage.err = cause },
		"findings": func(world rig) { world.findings.err = cause },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			world := newRig()
			breakIt(world)

			_, err := world.handler().Execute(context.Background(), query(t, testCaseFile))

			require.ErrorIs(t, err, cause)
			assert.NotErrorIs(t, err, sourcefile.ErrProjectNotFound)
		})
	}
}
