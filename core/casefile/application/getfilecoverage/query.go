package getfilecoverage

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Query struct {
	tenantID   tenant.TenantID
	caseFileID casefilevo.CaseFileID
	filePath   string
}

func NewQuery(rawTenantID, rawCaseFileID, filePath string) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(rawCaseFileID) == "" {
		return Query{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidQuery)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: case file id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(filePath) == "" {
		return Query{}, fmt.Errorf("%w: filePath must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, caseFileID: caseFileID, filePath: filePath}, nil
}

func (q Query) TenantID() tenant.TenantID         { return q.tenantID }
func (q Query) CaseFileID() casefilevo.CaseFileID { return q.caseFileID }
func (q Query) FilePath() string                  { return q.filePath }
