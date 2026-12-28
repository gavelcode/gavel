package openworkspace

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/application/registerdeclared"
)

type Loader interface {
	Execute(ctx context.Context, query loadgavelspace.Query) (loadgavelspace.Result, error)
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
	options := []loadgavelspace.QueryOption{
		loadgavelspace.WithConfigPath(query.ConfigPath()),
		loadgavelspace.WithServer(query.ServerAddress(), query.ServerToken()),
	}
	if query.Project() != "" {
		options = append(options, loadgavelspace.WithProjectFilter(query.Project()))
	}
	loadQuery, err := loadgavelspace.NewQuery(query.Workspace(), options...)
	if err != nil {
		return Result{}, fmt.Errorf("open the workspace: %w", err)
	}
	loaded, err := h.loader.Execute(ctx, loadQuery)
	if err != nil {
		return Result{}, fmt.Errorf("open the workspace: %w", err)
	}
	if query.ToJudge() && loaded.View.ArchPolicyError != "" {
		return Result{}, UnusableArchitectureError{reason: loaded.View.ArchPolicyError}
	}
	command, err := registerdeclared.NewCommand(loaded)
	if err != nil {
		return Result{}, fmt.Errorf("register the declared projects: %w", err)
	}
	registered, err := h.registrar.Execute(ctx, command)
	if err != nil {
		return Result{}, fmt.Errorf("register the declared projects: %w", err)
	}
	return Result{View: registered.View}, nil
}
