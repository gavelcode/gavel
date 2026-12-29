package v1integration_test

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	gsget "github.com/usegavel/gavel/core/project/application/gavelspace/get"
	gslist "github.com/usegavel/gavel/core/project/application/gavelspace/list"
	projectlist "github.com/usegavel/gavel/core/project/application/list"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	gavelspacevo "github.com/usegavel/gavel/core/project/domain/valueobjects/gavelspace"
	memgavelspace "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

type gavelspaceStore struct {
	*memgavelspace.GavelspaceRepository
	mu        sync.Mutex
	byName    map[string]gavelspaceagg.Gavelspace
	createdAt map[string]time.Time
	clock     func() time.Time
	limits    *limitRecorder
}

func newGavelspaceStore(clock func() time.Time) *gavelspaceStore {
	return &gavelspaceStore{
		GavelspaceRepository: memgavelspace.NewGavelspaceRepository(),
		byName:               make(map[string]gavelspaceagg.Gavelspace),
		createdAt:            make(map[string]time.Time),
		clock:                clock,
	}
}

func (s *gavelspaceStore) Save(ctx context.Context, saved gavelspaceagg.Gavelspace) error {
	if err := s.GavelspaceRepository.Save(ctx, saved); err != nil {
		return fmt.Errorf("save gavelspace in the fake store: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := saved.ID().String()
	s.byName[name] = saved
	if _, seen := s.createdAt[name]; !seen {
		s.createdAt[name] = s.clock()
	}
	return nil
}

func (s *gavelspaceStore) Delete(ctx context.Context, tenantID tenant.TenantID, name gavelspacevo.GavelspaceID) error {
	if err := s.GavelspaceRepository.Delete(ctx, tenantID, name); err != nil {
		return fmt.Errorf("delete gavelspace in the fake store: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.createdAt, name.String())
	delete(s.byName, name.String())
	return nil
}

func (s *gavelspaceStore) List(_ context.Context, _ tenant.TenantID, limit, offset int) ([]gslist.GavelspaceSummary, int, error) {
	s.limits.record(limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.byName))
	for n := range s.byName {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		return names[i] < names[j]
	})
	total := len(names)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := names[offset:end]

	out := make([]gslist.GavelspaceSummary, 0, len(page))
	for _, n := range page {
		gs := s.byName[n]
		out = append(out, gslist.GavelspaceSummary{
			Name:         n,
			ProjectCount: len(gs.Projects()),
			CreatedAt:    s.createdAt[n],
		})
	}
	return out, total, nil
}

func (s *gavelspaceStore) GetByName(_ context.Context, _ tenant.TenantID, name string) (*gsget.Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gs, ok := s.byName[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", failure.New("gavelspace not found", failure.NotFound), name)
	}
	ids := make([]string, 0, len(gs.Projects()))
	for _, p := range gs.Projects() {
		ids = append(ids, p.String())
	}
	return &gsget.Record{Name: name, ProjectIDs: ids, CreatedAt: s.createdAt[name]}, nil
}

func (s *gavelspaceStore) SummariesOrderedByName(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) ([]projectlist.ProjectSummary, error) {
	summaries := make([]projectlist.ProjectSummary, 0, len(projectIDs))
	for _, id := range projectIDs {
		summaries = append(summaries, projectlist.ProjectSummary{ID: id.String(), Key: id.String(), Name: id.String()})
	}
	return summaries, nil
}

func (s *gavelspaceStore) OwnerOf(_ context.Context, _ tenant.TenantID, projectID projectvo.ProjectID) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, held := range s.byName {
		if slices.ContainsFunc(held.Projects(), projectID.Equal) {
			return name, true, nil
		}
	}
	return "", false, nil
}
