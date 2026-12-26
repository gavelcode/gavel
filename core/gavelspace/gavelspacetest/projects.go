package gavelspacetest

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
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

func (projects *KnownProjects) Exists(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID) (bool, error) {
	if projects.Err != nil {
		return false, projects.Err
	}
	for _, id := range projects.ByKey {
		if id.Equal(projectID) {
			return true, nil
		}
	}
	return false, nil
}

func (projects *KnownProjects) IDsOf(_ context.Context, _ tenant.TenantID, keys []projectvo.Key) (map[string]projectvo.ProjectID, error) {
	if projects.Err != nil {
		return nil, projects.Err
	}
	found := make(map[string]projectvo.ProjectID, len(keys))
	for _, key := range keys {
		if id, ok := projects.ByKey[key.String()]; ok {
			found[key.String()] = id
		}
	}
	return found, nil
}
