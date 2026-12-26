package v1integration

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	gsget "github.com/usegavel/gavel/core/gavelspace/application/get"
	gslist "github.com/usegavel/gavel/core/gavelspace/application/list"
	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

type gavelspaceStore struct {
	mu        sync.Mutex
	byName    map[string]aggregates.Gavelspace
	createdAt map[string]time.Time
	clock     func() time.Time
	limits    *limitRecorder
}

func newGavelspaceStore(clock func() time.Time) *gavelspaceStore {
	return &gavelspaceStore{
		byName:    make(map[string]aggregates.Gavelspace),
		createdAt: make(map[string]time.Time),
		clock:     clock,
	}
}

func (s *gavelspaceStore) Save(_ context.Context, gs aggregates.Gavelspace) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := gs.ID().String()
	s.byName[name] = gs
	if _, seen := s.createdAt[name]; !seen {
		s.createdAt[name] = s.clock()
	}
	return nil
}

func (s *gavelspaceStore) FindByName(_ context.Context, _ tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gs, ok := s.byName[name.String()]
	if !ok {
		return aggregates.Gavelspace{}, fmt.Errorf("%w: %s", failure.New("gavelspace not found", failure.NotFound), name.String())
	}
	return gs, nil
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
		return s.createdAt[names[i]].After(s.createdAt[names[j]])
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
		ids = append(ids, p.ID().String())
	}
	return &gsget.Record{Name: name, ProjectIDs: ids, CreatedAt: s.createdAt[name]}, nil
}

func (s *gavelspaceStore) RefsOf(_ context.Context, _ tenant.TenantID, projectIDs []string) ([]gsget.ProjectRefView, error) {
	refs := make([]gsget.ProjectRefView, 0, len(projectIDs))
	for _, id := range projectIDs {
		refs = append(refs, gsget.ProjectRefView{ID: id, Key: id, Name: id})
	}
	return refs, nil
}
