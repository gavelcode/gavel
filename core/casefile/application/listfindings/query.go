package listfindings

import (
	"fmt"
	"strings"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/changes"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type Query struct {
	tenantID tenant.TenantID
	filters  Filters
	limit    int
	offset   int
}

func NewQuery(rawTenantID string, criteria Criteria, limit, offset int) (Query, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Query{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidQuery)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	filters, err := filtersOf(criteria)
	if err != nil {
		return Query{}, err
	}
	if limit <= 0 {
		return Query{}, fmt.Errorf("%w: limit must be greater than zero", ErrInvalidQuery)
	}
	if offset < 0 {
		return Query{}, fmt.Errorf("%w: offset must not be negative", ErrInvalidQuery)
	}
	return Query{tenantID: tenantID, filters: filters, limit: limit, offset: offset}, nil
}

func filtersOf(criteria Criteria) (Filters, error) {
	filters := Filters{
		Tool:        criteria.Tool,
		FilePath:    criteria.FilePath,
		Fingerprint: criteria.Fingerprint,
		Gavelspace:  criteria.Gavelspace,
	}
	if strings.TrimSpace(criteria.Severity) != "" {
		severity, err := finding.NewSeverity(criteria.Severity)
		if err != nil {
			return Filters{}, fmt.Errorf("%w: severity: %w", ErrInvalidQuery, err)
		}
		filters.Severity = severity
	}
	if strings.TrimSpace(criteria.Status) != "" {
		status, err := changes.NewStatus(criteria.Status)
		if err != nil {
			return Filters{}, fmt.Errorf("%w: status: %w", ErrInvalidQuery, err)
		}
		filters.Status = status
	}
	if strings.TrimSpace(criteria.ProjectID) != "" {
		projectID, err := projectvo.ParseProjectID(criteria.ProjectID)
		if err != nil {
			return Filters{}, fmt.Errorf("%w: project id: %w", ErrInvalidQuery, err)
		}
		filters.ProjectID = projectID
	}
	if strings.TrimSpace(criteria.CaseFileID) != "" {
		caseFileID, err := casefilevo.ParseCaseFileID(criteria.CaseFileID)
		if err != nil {
			return Filters{}, fmt.Errorf("%w: case file id: %w", ErrInvalidQuery, err)
		}
		filters.CaseFileID = caseFileID
	}
	return filters, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) Filters() Filters          { return q.filters }
func (q Query) Limit() int                { return q.limit }
func (q Query) Offset() int               { return q.offset }
