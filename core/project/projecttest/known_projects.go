package projecttest

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type KnownProjects struct {
	ByKey map[string]projectvo.ProjectID
	Err   error
}

func NewKnownProjects(known ...projectvo.ProjectID) *KnownProjects {
	projects := &KnownProjects{ByKey: make(map[string]projectvo.ProjectID, len(known))}
	for _, id := range known {
		projects.ByKey["key-"+id.String()] = id
	}
	return projects
}

func (projects *KnownProjects) Know(key string, id projectvo.ProjectID) {
	projects.ByKey[key] = id
}

func (projects *KnownProjects) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) (map[string]string, error) {
	if projects.Err != nil {
		return nil, projects.Err
	}
	keys := make(map[string]string, len(projectIDs))
	for key, id := range projects.ByKey {
		for _, asked := range projectIDs {
			if id.Equal(asked) {
				keys[id.String()] = key
			}
		}
	}
	return keys, nil
}

func (projects *KnownProjects) IDOf(_ context.Context, _ tenant.TenantID, key string) (string, error) {
	if projects.Err != nil {
		return "", projects.Err
	}
	id, ok := projects.ByKey[key]
	if !ok {
		return "", fmt.Errorf("%w: %s", failure.New("project not found", failure.NotFound), key)
	}
	return id.String(), nil
}
