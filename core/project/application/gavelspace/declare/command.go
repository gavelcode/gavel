package declare

import (
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
)

const MaxProjects = 100

type Command struct {
	tenantID tenant.TenantID
	name     gavelspacevo.GavelspaceID
	keys     []projectvo.Key
}

func NewCommand(tenantID, name string, projectKeys []string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	gavelspaceID, err := gavelspacevo.NewGavelspaceID(name)
	if err != nil {
		return Command{}, fmt.Errorf("%w: gavelspace name: %w", ErrInvalidCommand, err)
	}
	if len(projectKeys) == 0 {
		return Command{}, fmt.Errorf("%w: project_keys must name at least one project", ErrInvalidCommand)
	}
	if len(projectKeys) > MaxProjects {
		return Command{}, fmt.Errorf("%w: project_keys names %d projects, at most %d are accepted", ErrInvalidCommand, len(projectKeys), MaxProjects)
	}
	keys := make([]projectvo.Key, 0, len(projectKeys))
	for _, raw := range projectKeys {
		key, err := projectvo.NewKey(raw)
		if err != nil {
			return Command{}, fmt.Errorf("%w: project key %q: %w", ErrInvalidCommand, raw, err)
		}
		if !slices.ContainsFunc(keys, key.Equal) {
			keys = append(keys, key)
		}
	}
	return Command{tenantID: tenantKey, name: gavelspaceID, keys: keys}, nil
}

func (c Command) TenantID() tenant.TenantID       { return c.tenantID }
func (c Command) Name() gavelspacevo.GavelspaceID { return c.name }
func (c Command) ProjectKeys() []projectvo.Key    { return slices.Clone(c.keys) }
