package gavelspaceworkspace

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/gavelspace/application/resolveserver"
)

var _ listserverruns.Servers = (*RunsServers)(nil)

type RunsServers struct {
	resolve   *resolveserver.Handler
	workspace func() (string, error)
}

func NewRunsServers(resolve *resolveserver.Handler, workspace func() (string, error)) *RunsServers {
	if resolve == nil {
		panic("gavelspaceworkspace: resolveserver handler must not be nil")
	}
	if workspace == nil {
		panic("gavelspaceworkspace: workspace resolver must not be nil")
	}
	return &RunsServers{resolve: resolve, workspace: workspace}
}

func (s *RunsServers) Resolve(ctx context.Context, address, token string) (listserverruns.Server, error) {
	root, err := s.workspace()
	if err != nil {
		root = ""
	}
	query, err := resolveserver.NewQuery(root, address, token)
	if err != nil {
		return listserverruns.Server{}, gavelspaceError{cause: err}
	}
	resolved, err := s.resolve.Execute(ctx, query)
	if err != nil {
		return listserverruns.Server{}, gavelspaceError{cause: err}
	}
	return listserverruns.Server{Address: resolved.Address, Token: resolved.Token}, nil
}
