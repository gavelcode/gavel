package getsource

import (
	"fmt"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID   tenant.TenantID
	caseFileID casefilevo.CaseFileID
	path       casefilevo.SourcePath
}

func NewQuery(rawTenantID, rawCaseFileID, rawPath string) (Query, error) {
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: case file id: %w", ErrInvalidQuery, err)
	}
	path, err := casefilevo.NewSourcePath(rawPath)
	if err != nil {
		return Query{}, fmt.Errorf("%w: path: %w", ErrInvalidQuery, err)
	}
	return Query{tenantID: tenantID, caseFileID: caseFileID, path: path}, nil
}

func (q Query) TenantID() tenant.TenantID         { return q.tenantID }
func (q Query) CaseFileID() casefilevo.CaseFileID { return q.caseFileID }
func (q Query) Path() casefilevo.SourcePath       { return q.path }
