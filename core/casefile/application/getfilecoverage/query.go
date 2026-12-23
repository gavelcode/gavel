package getfilecoverage

import (
	"fmt"
	"strings"
)

type Query struct {
	tenantID   string
	caseFileID string
	filePath   string
}

func NewQuery(tenantID, caseFileID, filePath string) (Query, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(caseFileID) == "" {
		return Query{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidQuery)
	}
	if strings.TrimSpace(filePath) == "" {
		return Query{}, fmt.Errorf("%w: filePath must not be empty", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, caseFileID: caseFileID, filePath: filePath}, nil
}

func (q Query) TenantID() string   { return q.tenantID }
func (q Query) CaseFileID() string { return q.caseFileID }
func (q Query) FilePath() string   { return q.filePath }
