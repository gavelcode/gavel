package savesource_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
	"github.com/usegavel/gavel/core/supporting/application/savesource"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeProjects struct {
	err    error
	called bool
}

func (f *fakeProjects) IDOf(context.Context, tenant.TenantID, string) (string, error) {
	f.called = true
	return "p-1", f.err
}

type saved struct {
	projectID, commit, path, contentType string
	content                              []byte
}

type fakeBlobs struct {
	saved []saved
	err   error
}

func (f *fakeBlobs) Fetch(context.Context, string, string, string) ([]byte, string, error) {
	return nil, "", nil
}

func (f *fakeBlobs) Save(_ context.Context, projectID, commit, path string, content []byte, contentType string) error {
	if f.err != nil {
		return f.err
	}
	f.saved = append(f.saved, saved{projectID, commit, path, contentType, content})
	return nil
}

func TestNewHandlerPanicsOnNilCollaborators(t *testing.T) {
	assert.Panics(t, func() { savesource.NewHandler(nil, &fakeBlobs{}) })
	assert.Panics(t, func() { savesource.NewHandler(&fakeProjects{}, nil) })
}

func TestNewCommandRefusesWhatCannotBeSaved(t *testing.T) {
	_, err := savesource.NewCommand(testTenant, "core", "  ", nil)
	require.ErrorIs(t, err, savesource.ErrCommitRequired)
	assert.Equal(t, failure.Validation, failure.Of(err))

	_, err = savesource.NewCommand("nope", "core", "abc", nil)
	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	require.ErrorContains(t, err, "tenant id")

	_, err = savesource.NewCommand(testTenant, " ", "abc", nil)
	require.ErrorIs(t, err, savesource.ErrInvalidCommand)
	require.ErrorContains(t, err, "project key")
}

func TestNewCommandSkipsBlankAndUnsafePathsInSilence(t *testing.T) {
	cmd, err := savesource.NewCommand(testTenant, "core", " abc ", []savesource.File{
		{Path: "main.go", Content: "a"},
		{Path: "  ", Content: "b"},
		{Path: "../etc/passwd", Content: "c"},
		{Path: "/abs", Content: "d"},
		{Path: " data.json ", Content: "e"},
	})

	require.NoError(t, err)
	assert.Equal(t, "abc", cmd.Commit())
	require.Len(t, cmd.Files(), 2)
	assert.Equal(t, "data.json", cmd.Files()[1].Path.String())
}

func TestExecuteSavesEveryFileWithItsContentType(t *testing.T) {
	projects, blobs := &fakeProjects{}, &fakeBlobs{}
	cmd, err := savesource.NewCommand(testTenant, "core", "abc", []savesource.File{{Path: "main.go", Content: "package main"}, {Path: "d.json", Content: "{}"}})
	require.NoError(t, err)

	require.NoError(t, savesource.NewHandler(projects, blobs).Execute(context.Background(), cmd))

	assert.Equal(t, []saved{
		{"p-1", "abc", "main.go", "text/plain; charset=utf-8", []byte("package main")},
		{"p-1", "abc", "d.json", "application/json; charset=utf-8", []byte("{}")},
	}, blobs.saved)
}

func TestExecuteWithoutFilesDoesNotEvenLookForTheProject(t *testing.T) {
	projects := &fakeProjects{err: failure.New("nf", failure.NotFound)}
	cmd, err := savesource.NewCommand(testTenant, "core", "abc", nil)
	require.NoError(t, err)

	require.NoError(t, savesource.NewHandler(projects, &fakeBlobs{}).Execute(context.Background(), cmd))

	assert.False(t, projects.called)
}

func TestExecuteSaysTheProjectIsUnknown(t *testing.T) {
	projects := &fakeProjects{err: failure.New("nf", failure.NotFound)}
	cmd, err := savesource.NewCommand(testTenant, "core", "abc", []savesource.File{{Path: "a.go"}})
	require.NoError(t, err)

	err = savesource.NewHandler(projects, &fakeBlobs{}).Execute(context.Background(), cmd)

	require.ErrorIs(t, err, sourcefile.ErrProjectNotFound)
}

func TestExecuteKeepsTheCauseOfWhatFails(t *testing.T) {
	cause := errors.New("disk full")
	cmd, err := savesource.NewCommand(testTenant, "core", "abc", []savesource.File{{Path: "a.go"}})
	require.NoError(t, err)

	require.ErrorIs(t, savesource.NewHandler(&fakeProjects{err: cause}, &fakeBlobs{}).Execute(context.Background(), cmd), cause)
	require.ErrorIs(t, savesource.NewHandler(&fakeProjects{}, &fakeBlobs{err: cause}).Execute(context.Background(), cmd), cause)
}
