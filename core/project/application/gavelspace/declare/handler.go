package declare

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/revisegavelspace"
	"github.com/usegavel/gavel/core/project/application/getid"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Handler struct {
	reviser *revisegavelspace.Reviser
	ids     *getid.Handler
}

func NewHandler(gavelspaces repositories.GavelspaceRepository, ids *getid.Handler) *Handler {
	if gavelspaces == nil {
		panic("declare: gavelspaces repository must not be nil")
	}
	if ids == nil {
		panic("declare: getid handler must not be nil")
	}
	return &Handler{reviser: revisegavelspace.NewReviser(gavelspaces), ids: ids}
}

func (h *Handler) Execute(ctx context.Context, cmd Command) (Result, error) {
	keys := cmd.ProjectKeys()
	found, err := h.idsOf(ctx, cmd.TenantID(), keys)
	if err != nil {
		return Result{}, fmt.Errorf("find the projects of the declaration: %w", err)
	}
	ids := make([]projectvo.ProjectID, 0, len(keys))
	keyOf := make(map[string]string, len(keys))
	var missing []string
	for _, key := range keys {
		projectID, ok := found[key.String()]
		if !ok {
			missing = append(missing, key.String())
			continue
		}
		ids = append(ids, projectID)
		keyOf[projectID.String()] = key.String()
	}
	if len(missing) > 0 {
		return Result{}, unknownProjectsError{keys: missing}
	}

	var added []string
	revision, err := h.reviser.ReviseOrCreate(ctx, cmd.TenantID(), cmd.Name(), func(gavelspace *gavelspaceagg.Gavelspace, now time.Time) (bool, error) {
		adopted, err := gavelspace.Adopt(ids, now)
		if err != nil {
			return false, fmt.Errorf("adopt the projects of the declaration: %w", err)
		}
		added = added[:0]
		for _, projectID := range adopted {
			added = append(added, keyOf[projectID.String()])
		}
		return len(adopted) > 0, nil
	})
	var taken *gavelspaceagg.ProjectTakenError
	if errors.As(err, &taken) {
		return Result{}, fmt.Errorf("declare gavelspace %s: %w", cmd.Name(), taken.Called(keyOf[taken.Project().String()]))
	}
	if err != nil {
		return Result{}, fmt.Errorf("declare gavelspace %s: %w", cmd.Name(), err)
	}
	return Result{Created: revision.Created, Added: added, Events: revision.Events}, nil
}

func (h *Handler) idsOf(ctx context.Context, tenantID tenant.TenantID, keys []projectvo.Key) (map[string]projectvo.ProjectID, error) {
	found := make(map[string]projectvo.ProjectID, len(keys))
	for _, key := range keys {
		query, err := getid.NewQuery(tenantID.String(), key.String())
		if err != nil {
			return nil, fmt.Errorf("project id query: %w", err)
		}
		result, err := h.ids.Execute(ctx, query)
		if failure.Of(err) == failure.NotFound {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("id of project %q: %w", key, err)
		}
		id, err := projectvo.ParseProjectID(result.ID)
		if err != nil {
			return nil, unreadableProjectError{key: key.String(), cause: fmt.Errorf("id: %w", err)}
		}
		found[key.String()] = id
	}
	return found, nil
}
