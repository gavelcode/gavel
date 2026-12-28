package savesource_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/savesource"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
)

const (
	testTenant   = "22222222-2222-2222-2222-222222222222"
	testCaseFile = "33333333-3333-3333-3333-333333333333"
)

type fakeStore struct {
	tenantID   tenant.TenantID
	caseFileID casefilevo.CaseFileID
	files      []savesource.SourceFile
	err        error
	calls      int
}

func (f *fakeStore) Save(_ context.Context, tenantID tenant.TenantID, caseFileID casefilevo.CaseFileID, files []savesource.SourceFile) error {
	f.calls++
	f.tenantID, f.caseFileID, f.files = tenantID, caseFileID, files
	return f.err
}

func paths(files []savesource.SourceFile) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		out = append(out, file.Path.String())
	}
	return out
}

func TestNewHandlerPanicsWithoutAStore(t *testing.T) {
	assert.Panics(t, func() { savesource.NewHandler(nil) })
}

func TestNewCommandRefusesAnEmptyUpload(t *testing.T) {
	_, err := savesource.NewCommand(testTenant, testCaseFile, nil)

	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewCommandRefusesMoreFilesThanTheContractAllows(t *testing.T) {
	files := make([]savesource.File, 0, savesource.MaxFiles+1)
	for index := 0; index <= savesource.MaxFiles; index++ {
		files = append(files, savesource.File{Path: fmt.Sprintf("f%d.go", index), Content: "x"})
	}

	_, err := savesource.NewCommand(testTenant, testCaseFile, files)

	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "500")
}

func TestNewCommandAcceptsTheMostFilesTheContractAllows(t *testing.T) {
	files := make([]savesource.File, 0, savesource.MaxFiles)
	for index := 0; index < savesource.MaxFiles; index++ {
		files = append(files, savesource.File{Path: fmt.Sprintf("f%d.go", index), Content: "x"})
	}

	command, err := savesource.NewCommand(testTenant, testCaseFile, files)

	require.NoError(t, err)
	assert.Len(t, command.Files(), savesource.MaxFiles)
}

func TestNewCommandRefusesTheWholeUploadAndNamesThePathThatIsNotAcceptable(t *testing.T) {
	files := []savesource.File{{Path: "ok.go", Content: "x"}, {Path: "../secret", Content: "y"}}

	_, err := savesource.NewCommand(testTenant, testCaseFile, files)

	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	require.ErrorIs(t, err, casefilevo.ErrInvalidSourcePath)
	assert.Contains(t, err.Error(), "../secret")
}

func TestNewCommandRefusesIdsThatAreNotUuids(t *testing.T) {
	file := []savesource.File{{Path: "a.go", Content: "x"}}

	_, err := savesource.NewCommand("not-a-uuid", testCaseFile, file)
	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "tenant id")

	_, err = savesource.NewCommand(testTenant, "not-a-uuid", file)
	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	assert.Contains(t, err.Error(), "case file id")
}

func TestNewCommandKeepsOnePathForTheFilesThatNameTheSameFileTheLastContentWins(t *testing.T) {
	files := []savesource.File{
		{Path: "./b.go", Content: "old"},
		{Path: "a.go", Content: "a"},
		{Path: "a/../b.go", Content: "new"},
	}

	command, err := savesource.NewCommand(testTenant, testCaseFile, files)

	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "b.go"}, paths(command.Files()))
	assert.Equal(t, "new", command.Files()[1].Content)
}

func TestExecuteSavesTheFilesIntoTheCaseFileOfTheTenant(t *testing.T) {
	store := &fakeStore{}
	command, err := savesource.NewCommand(testTenant, testCaseFile, []savesource.File{{Path: "./a.go", Content: "package a"}})
	require.NoError(t, err)

	result, err := savesource.NewHandler(store).Execute(context.Background(), command)

	require.NoError(t, err)
	assert.Equal(t, 1, result.Saved)
	assert.Equal(t, testTenant, store.tenantID.String())
	assert.Equal(t, testCaseFile, store.caseFileID.String())
	assert.Equal(t, []string{"a.go"}, paths(store.files))
}

func TestExecuteSaysThatTheCaseFileDoesNotExist(t *testing.T) {
	store := &fakeStore{err: fmt.Errorf("lock the case file: %w", casefileagg.ErrCaseFileNotFound)}
	command, err := savesource.NewCommand(testTenant, testCaseFile, []savesource.File{{Path: "a.go", Content: "x"}})
	require.NoError(t, err)

	_, err = savesource.NewHandler(store).Execute(context.Background(), command)

	require.ErrorIs(t, err, casefileagg.ErrCaseFileNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteSaysWhatItWasDoingWhenTheStoreFails(t *testing.T) {
	store := &fakeStore{err: errors.New("the database is down")}
	command, err := savesource.NewCommand(testTenant, testCaseFile, []savesource.File{{Path: "a.go", Content: "x"}})
	require.NoError(t, err)

	_, err = savesource.NewHandler(store).Execute(context.Background(), command)

	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "save the source of the case file"), err.Error())
	assert.Contains(t, err.Error(), "the database is down")
}
