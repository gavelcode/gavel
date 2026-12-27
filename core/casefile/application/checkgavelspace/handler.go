package checkgavelspace

import (
	"context"
	"fmt"

	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	owners Owners
	keys   ProjectKeys
}

func NewHandler(owners Owners, keys ProjectKeys) *Handler {
	if owners == nil {
		panic("checkgavelspace: owners must not be nil")
	}
	if keys == nil {
		panic("checkgavelspace: project keys must not be nil")
	}
	return &Handler{owners: owners, keys: keys}
}

func (h *Handler) Execute(ctx context.Context, query Query) error {
	owner, owned, err := h.owners.OwnerOf(ctx, query.TenantID(), query.ProjectID())
	if err != nil {
		return fmt.Errorf("check that the project may be judged in gavelspace %s: %w", query.Gavelspace(), err)
	}
	if !owned || owner == query.Gavelspace() {
		return nil
	}
	keys, err := h.keys.KeysOf(ctx, query.TenantID(), []projectvo.ProjectID{query.ProjectID()})
	if err != nil {
		return fmt.Errorf("name the project %s that belongs to gavelspace %s: %w", query.ProjectID(), owner, err)
	}
	name, known := keys[query.ProjectID().String()]
	if !known {
		name = query.ProjectID().String()
	}
	return projectTakenError{project: name, owner: owner}
}
