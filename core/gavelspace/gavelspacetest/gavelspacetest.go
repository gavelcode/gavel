package gavelspacetest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/workspace"
)

func ID(tb testing.TB, value string) valueobjects.GavelspaceID {
	tb.Helper()
	id, err := valueobjects.NewGavelspaceID(value)
	require.NoError(tb, err)
	return id
}

func Server(tb testing.TB, address, token string) valueobjects.ServerConfig {
	tb.Helper()
	server, err := valueobjects.NewServerConfig(address, token)
	require.NoError(tb, err)
	return server
}

func Projects(tb testing.TB, projects ...declaredproject.Project) declaredproject.Projects {
	tb.Helper()
	declared := declaredproject.Projects{}
	for _, project := range projects {
		var err error
		declared, err = declared.Add(project)
		require.NoError(tb, err)
	}
	return declared
}

var Moment = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)

func Declaration(tb testing.TB, name string, declared workspace.Workspace, projects ...declaredproject.Project) declaration.Declaration {
	tb.Helper()
	built, err := declaration.New(ID(tb, name), Projects(tb, projects...), declared)
	require.NoError(tb, err)
	return built
}
