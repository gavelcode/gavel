package openworkspace

import (
	"context"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/application/registerdeclared"
)

type Loader interface {
	Execute(ctx context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error)
}

type Registrar interface {
	Execute(ctx context.Context, command registerdeclared.Command) (registerdeclared.Result, error)
}

type Handler struct {
	loader    Loader
	registrar Registrar
}

func NewHandler(loader Loader, registrar Registrar) *Handler {
	if loader == nil {
		panic("openworkspace: loader must not be nil")
	}
	if registrar == nil {
		panic("openworkspace: registrar must not be nil")
	}
	return &Handler{loader: loader, registrar: registrar}
}

func (h *Handler) Execute(ctx context.Context, query Query) (Result, error) {
	options := []loaddeclaration.QueryOption{
		loaddeclaration.WithConfigPath(query.ConfigPath()),
		loaddeclaration.WithServer(query.ServerAddress(), query.ServerToken()),
	}
	if query.Project() != "" {
		options = append(options, loaddeclaration.WithProjectFilter(query.Project()))
	}
	loadQuery, err := loaddeclaration.NewQuery(query.Workspace(), options...)
	if err != nil {
		return Result{}, asItIs(err)
	}
	loaded, err := h.loader.Execute(ctx, loadQuery)
	if err != nil {
		return Result{}, asItIs(err)
	}
	if query.ToJudge() && loaded.View.ArchPolicyError != "" {
		return Result{}, UnusableArchitectureError{reason: loaded.View.ArchPolicyError}
	}
	command, err := registerdeclared.NewCommand(loaded)
	if err != nil {
		return Result{}, asItIs(err)
	}
	registered, err := h.registrar.Execute(ctx, command)
	if err != nil {
		return Result{}, asItIs(err)
	}
	return Result{View: registered.View}, nil
}

func (h *Handler) Declared(ctx context.Context, query Query) ([]string, error) {
	loadQuery, err := loaddeclaration.NewQuery(query.Workspace(), loaddeclaration.WithConfigPath(query.ConfigPath()))
	if err != nil {
		return nil, asItIs(err)
	}
	loaded, err := h.loader.Execute(ctx, loadQuery)
	if err != nil {
		return nil, asItIs(err)
	}
	names := make([]string, 0, len(loaded.View.Projects))
	for _, project := range loaded.View.Projects {
		names = append(names, project.Name)
	}
	return names, nil
}
