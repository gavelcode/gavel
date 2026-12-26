package source_test

import (
	"context"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/filecoverage"
	"github.com/usegavel/gavel/core/supporting/application/filefindings"
	"github.com/usegavel/gavel/core/supporting/application/getsource"
	"github.com/usegavel/gavel/core/supporting/application/projectids"
	"github.com/usegavel/gavel/core/supporting/application/savesource"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
	"github.com/usegavel/gavel/core/supporting/userinterface/api/source"
)

type fakeBlobs struct {
	content []byte
	ct      string
	err     error
}

func (f *fakeBlobs) Fetch(_ context.Context, _, _, _ string) ([]byte, string, error) {
	return f.content, f.ct, f.err
}

func (f *fakeBlobs) Save(_ context.Context, _, _, _ string, _ []byte, _ string) error {
	return nil
}

type savedFile struct {
	projectID   string
	commitSHA   string
	path        string
	contentType string
	content     []byte
}

type trackingBlobs struct {
	fakeBlobs
	saved []savedFile
}

func (t *trackingBlobs) Save(_ context.Context, projectID, commitSHA, path string, content []byte, contentType string) error {
	t.saved = append(t.saved, savedFile{
		projectID:   projectID,
		commitSHA:   commitSHA,
		path:        path,
		contentType: contentType,
		content:     content,
	})
	return nil
}

type notFoundBlobs struct{}

func (n *notFoundBlobs) Fetch(_ context.Context, _, _, _ string) ([]byte, string, error) {
	return nil, "", failure.New("not found", failure.NotFound)
}

func (n *notFoundBlobs) Save(_ context.Context, _, _, _ string, _ []byte, _ string) error {
	return nil
}

type fakeCoverageFetcher struct {
	result *filecoverage.Coverage
	err    error
	tenant string
}

func (f *fakeCoverageFetcher) Fetch(_ context.Context, tenantID tenant.TenantID, _ uuid.UUID, _ string) (*filecoverage.Coverage, error) {
	f.tenant = tenantID.String()
	return f.result, f.err
}

type fakeFindingFetcher struct {
	items []filefindings.Finding
	err   error
}

func (f *fakeFindingFetcher) Fetch(_ context.Context, _ tenant.TenantID, _ uuid.UUID, _ string) ([]filefindings.Finding, error) {
	return f.items, f.err
}

type fakeProjectIDs struct {
	id  string
	err error
}

func (f *fakeProjectIDs) IDOf(_ context.Context, _ tenant.TenantID, _ string) (string, error) {
	return f.id, f.err
}

func fakeProjectResolver(projectID string) *fakeProjectIDs {
	return &fakeProjectIDs{id: projectID}
}

func notFoundProjectResolver() *fakeProjectIDs {
	return &fakeProjectIDs{err: failure.New("not found", failure.NotFound)}
}

const testTenant = "22222222-2222-2222-2222-222222222222"

func authContext() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{TenantID: testTenant})
}

func newHandler(blobs sourcefile.Blobs, projects projectids.ProjectIDs, coverage filecoverage.Fetcher, findings filefindings.Fetcher) *source.Handler {
	return source.New(source.Deps{
		GetSource:  getsource.NewHandler(projects, blobs, coverage, findings),
		SaveSource: savesource.NewHandler(projects, blobs),
	})
}
