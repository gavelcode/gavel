package source_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/getsource"
	"github.com/usegavel/gavel/core/casefile/application/savesource"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/userinterface/api/source"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
	auth "github.com/usegavel/gavel/core/platform/userinterface/api/httpx/auth"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

var testCaseFile = uuid.MustParse("33333333-3333-3333-3333-333333333333")

type fakeStore struct {
	saved []savesource.SourceFile
	found getsource.Result
	err   error
}

func (f *fakeStore) Save(_ context.Context, _ tenant.TenantID, _ casefilevo.CaseFileID, files []savesource.SourceFile) error {
	f.saved = files
	return f.err
}

func (f *fakeStore) Find(context.Context, tenant.TenantID, casefilevo.CaseFileID, casefilevo.SourcePath) (getsource.Result, error) {
	return f.found, f.err
}

func newHandler(store *fakeStore) *source.Handler {
	return source.New(source.Deps{GetSource: getsource.NewHandler(store), SaveSource: savesource.NewHandler(store)})
}

func authContext() context.Context {
	return auth.WithPrincipal(context.Background(), &auth.Principal{TenantID: testTenant})
}

func upload(files ...gen.SourceFile) gen.UploadCaseFileSourceRequestObject {
	return gen.UploadCaseFileSourceRequestObject{Id: testCaseFile, Body: &gen.UploadCaseFileSourceRequest{Files: files}}
}

func TestNewPanicsWithoutItsUseCases(t *testing.T) {
	store := &fakeStore{}

	assert.Panics(t, func() { source.New(source.Deps{SaveSource: savesource.NewHandler(store)}) })
	assert.Panics(t, func() { source.New(source.Deps{GetSource: getsource.NewHandler(store)}) })
}

func TestUploadStoresTheFilesAndAnswersNoContent(t *testing.T) {
	store := &fakeStore{}

	resp, err := newHandler(store).UploadCaseFileSource(authContext(), upload(gen.SourceFile{Path: "./a.go", Content: "package a"}))

	require.NoError(t, err)
	assert.IsType(t, gen.UploadCaseFileSource204Response{}, resp)
	require.Len(t, store.saved, 1)
	assert.Equal(t, "a.go", store.saved[0].Path.String())
}

func TestUploadWithoutASessionIsUnauthorized(t *testing.T) {
	resp, err := newHandler(&fakeStore{}).UploadCaseFileSource(context.Background(), upload(gen.SourceFile{Path: "a.go"}))

	require.NoError(t, err)
	assert.IsType(t, gen.UploadCaseFileSource401JSONResponse{}, resp)
}

func TestUploadRefusesTheWholeRequestAndNamesThePath(t *testing.T) {
	store := &fakeStore{}

	resp, err := newHandler(store).UploadCaseFileSource(authContext(), upload(gen.SourceFile{Path: "a.go"}, gen.SourceFile{Path: "../b.go"}))

	require.NoError(t, err)
	refused, ok := resp.(gen.UploadCaseFileSource400JSONResponse)
	require.True(t, ok, "%T", resp)
	assert.Contains(t, refused.Title, "../b.go")
	assert.Empty(t, store.saved)
}

func TestUploadRefusesAnEmptyOrAMissingBodyAndTooManyFiles(t *testing.T) {
	handler := newHandler(&fakeStore{})
	tooMany := make([]gen.SourceFile, savesource.MaxFiles+1)
	for index := range tooMany {
		tooMany[index] = gen.SourceFile{Path: fmt.Sprintf("f%d.go", index)}
	}

	for name, request := range map[string]gen.UploadCaseFileSourceRequestObject{
		"no body":  {Id: testCaseFile},
		"no files": upload(),
		"501":      upload(tooMany...),
	} {
		resp, err := handler.UploadCaseFileSource(authContext(), request)

		require.NoError(t, err, name)
		assert.IsType(t, gen.UploadCaseFileSource400JSONResponse{}, resp, name)
	}
}

func TestUploadIntoACaseFileThatDoesNotExistIsNotFound(t *testing.T) {
	store := &fakeStore{err: fmt.Errorf("save: %w", casefileagg.ErrCaseFileNotFound)}

	_, err := newHandler(store).UploadCaseFileSource(authContext(), upload(gen.SourceFile{Path: "a.go"}))

	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestUploadPassesOnWhatTheStoreCouldNotDo(t *testing.T) {
	store := &fakeStore{err: errors.New("the database is down")}

	_, err := newHandler(store).UploadCaseFileSource(authContext(), upload(gen.SourceFile{Path: "a.go"}))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "the database is down")
}

func TestGetAnswersTheContentAndTheCoverageOfTheFile(t *testing.T) {
	store := &fakeStore{found: getsource.Result{Content: "package a", Coverage: &getsource.Coverage{Covered: []int{1, 2}, Uncovered: []int{3}}}}

	resp, err := newHandler(store).GetCaseFileSource(authContext(), gen.GetCaseFileSourceRequestObject{Id: testCaseFile, Params: gen.GetCaseFileSourceParams{Path: "a.go"}})

	require.NoError(t, err)
	found, ok := resp.(gen.GetCaseFileSource200JSONResponse)
	require.True(t, ok, "%T", resp)
	assert.Equal(t, "package a", found.Content)
	require.NotNil(t, found.Coverage)
	assert.Equal(t, []int32{1, 2}, found.Coverage.CoveredLines)
	assert.Equal(t, []int32{3}, found.Coverage.UncoveredLines)
}

func TestGetAnswersNoCoverageWhenTheRunMeasuredNone(t *testing.T) {
	store := &fakeStore{found: getsource.Result{Content: "x"}}

	resp, err := newHandler(store).GetCaseFileSource(authContext(), gen.GetCaseFileSourceRequestObject{Id: testCaseFile, Params: gen.GetCaseFileSourceParams{Path: "a.go"}})

	require.NoError(t, err)
	found, ok := resp.(gen.GetCaseFileSource200JSONResponse)
	require.True(t, ok, "%T", resp)
	assert.Nil(t, found.Coverage)
}

func TestGetRefusesAPathThatIsNotAcceptable(t *testing.T) {
	resp, err := newHandler(&fakeStore{}).GetCaseFileSource(authContext(), gen.GetCaseFileSourceRequestObject{Id: testCaseFile, Params: gen.GetCaseFileSourceParams{Path: "/etc/passwd"}})

	require.NoError(t, err)
	assert.IsType(t, gen.GetCaseFileSource400JSONResponse{}, resp)
}

func TestGetSaysNotFoundForTheCaseFileAndForTheFile(t *testing.T) {
	for name, notFound := range map[string]error{"case file": casefileagg.ErrCaseFileNotFound, "file": getsource.ErrSourceNotFound} {
		store := &fakeStore{err: fmt.Errorf("find: %w", notFound)}

		_, err := newHandler(store).GetCaseFileSource(authContext(), gen.GetCaseFileSourceRequestObject{Id: testCaseFile, Params: gen.GetCaseFileSourceParams{Path: "a.go"}})

		require.ErrorIs(t, err, notFound, name)
		assert.Equal(t, failure.NotFound, failure.Of(err), name)
	}
}

func TestGetWithoutASessionIsUnauthorized(t *testing.T) {
	resp, err := newHandler(&fakeStore{}).GetCaseFileSource(context.Background(), gen.GetCaseFileSourceRequestObject{Id: testCaseFile, Params: gen.GetCaseFileSourceParams{Path: "a.go"}})

	require.NoError(t, err)
	assert.IsType(t, gen.GetCaseFileSource401JSONResponse{}, resp)
}
