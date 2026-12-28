package gavelspaceworkspace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceworkspace"
	"github.com/usegavel/gavel/core/gavelspace/application/resolveserver"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/gavelconfig"
)

var _ listserverruns.Servers = (*gavelspaceworkspace.RunsServers)(nil)

const declaringServer = `
name: my-monorepo
server:
  url: https://gavel.example
  token: file-token
projects:
  - name: web
    pattern: //web/...
`

func serversOver(workspace func() (string, error)) *gavelspaceworkspace.RunsServers {
	return gavelspaceworkspace.NewRunsServers(resolveserver.NewHandler(gavelconfig.NewWorkspaceFinder()), workspace)
}

func TestRunsServersPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { gavelspaceworkspace.NewRunsServers(nil, func() (string, error) { return "", nil }) })
	assert.Panics(t, func() {
		gavelspaceworkspace.NewRunsServers(resolveserver.NewHandler(gavelconfig.NewWorkspaceFinder()), nil)
	})
}

func TestRunsServersTakesTheServerOfTheFile(t *testing.T) {
	server, err := serversOver(workspaceWith(t, ".gavel/gavel.yaml", declaringServer)).Resolve(context.Background(), "", "")

	require.NoError(t, err)
	assert.Equal(t, listserverruns.Server{Address: "https://gavel.example", Token: "file-token"}, server)
}

func TestRunsServersGivesTheTokenGivenToTheServerOfTheFileOnly(t *testing.T) {
	servers := serversOver(workspaceWith(t, ".gavel/gavel.yaml", declaringServer))

	same, err := servers.Resolve(context.Background(), "", "hand")
	require.NoError(t, err)
	other, err := servers.Resolve(context.Background(), "https://other.example", "")
	require.NoError(t, err)

	assert.Equal(t, listserverruns.Server{Address: "https://gavel.example", Token: "hand"}, same)
	assert.Equal(t, listserverruns.Server{Address: "https://other.example"}, other)
}

func TestRunsServersWorksOutsideAWorkspaceWhenAServerIsGiven(t *testing.T) {
	outside := func() (string, error) { return "", errors.New("not a Bazel workspace") }

	server, err := serversOver(outside).Resolve(context.Background(), "https://other.example", "hand")
	require.NoError(t, err)
	none, err := serversOver(outside).Resolve(context.Background(), "", "hand")
	require.NoError(t, err)

	assert.Equal(t, listserverruns.Server{Address: "https://other.example", Token: "hand"}, server)
	assert.False(t, none.Configured())
}

func TestRunsServersWithoutAFileHasNoServer(t *testing.T) {
	empty := func() (string, error) { return t.TempDir(), nil }

	server, err := serversOver(empty).Resolve(context.Background(), "", "")

	require.NoError(t, err)
	assert.False(t, server.Configured())
}

func TestRunsServersSaysWhenTheFileCannotBeRead(t *testing.T) {
	servers := serversOver(workspaceWith(t, ".gavel/gavel.yaml", "projects: [not a mapping"))

	_, err := servers.Resolve(context.Background(), "", "")
	require.ErrorIs(t, err, resolveserver.ErrUnreadableDeclaration)
	given, givenErr := servers.Resolve(context.Background(), "https://other.example", "")

	require.NoError(t, givenErr)
	assert.Equal(t, listserverruns.Server{Address: "https://other.example"}, given)
}
