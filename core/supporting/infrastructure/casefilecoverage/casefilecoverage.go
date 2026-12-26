package casefilecoverage

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/casefile/application/getfilecoverage"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/filecoverage"
)

var _ filecoverage.Fetcher = (*Resolver)(nil)

type Resolver struct {
	coverage *getfilecoverage.Handler
}

func New(coverage *getfilecoverage.Handler) *Resolver {
	if coverage == nil {
		panic("casefilecoverage: getfilecoverage handler must not be nil")
	}
	return &Resolver{coverage: coverage}
}

func (r *Resolver) Fetch(ctx context.Context, tenantID tenant.TenantID, caseFileID uuid.UUID, filePath string) (*filecoverage.Coverage, error) {
	query, err := getfilecoverage.NewQuery(tenantID.String(), caseFileID.String(), filePath)
	if err != nil {
		return nil, fmt.Errorf("file coverage query: %w", err)
	}
	found, err := r.coverage.Execute(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("coverage of file: %w", err)
	}
	if !found.Found {
		return nil, nil
	}
	return &filecoverage.Coverage{Covered: found.Covered, Uncovered: found.Uncovered}, nil
}
