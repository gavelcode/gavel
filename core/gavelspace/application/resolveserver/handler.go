package resolveserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
)

type Handler struct {
	finder Finder
}

func NewHandler(finder Finder) *Handler {
	if finder == nil {
		panic("resolveserver: finder must not be nil")
	}
	return &Handler{finder: finder}
}

func (h *Handler) Execute(_ context.Context, query Query) (Result, error) {
	declared, err := h.declaredServer(query)
	if err != nil {
		return Result{}, err
	}
	server, err := declared.GivenByHand(query.Address(), query.Token())
	if err != nil {
		return Result{}, fmt.Errorf("--server: %w", err)
	}
	return Result{Address: server.URL(), Token: server.Token()}, nil
}

func (h *Handler) declaredServer(query Query) (valueobjects.ServerConfig, error) {
	if query.Workspace() == "" {
		return valueobjects.ServerConfig{}, nil
	}
	found, err := h.finder.Load(query.Workspace(), "")
	switch {
	case err == nil:
		return found.Declaration.Workspace().Server(), nil
	case query.Address() != "", errors.Is(err, fs.ErrNotExist):
		return valueobjects.ServerConfig{}, nil
	default:
		return valueobjects.ServerConfig{}, fmt.Errorf("%w: %w", ErrUnreadableDeclaration, err)
	}
}
