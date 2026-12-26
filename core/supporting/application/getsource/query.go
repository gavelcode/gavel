package getsource

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/supporting/application/sourcefile"
)

type Query struct {
	tenantID   tenant.TenantID
	projectKey string
	commit     string
	path       sourcefile.Path
	caseFileID uuid.UUID
}

func NewQuery(tenantID, projectKey, commit, path, caseFileID string) (Query, error) {
	if strings.TrimSpace(commit) == "" || strings.TrimSpace(path) == "" {
		return Query{}, fmt.Errorf("%w: %w", ErrInvalidQuery, ErrCommitAndPathRequired)
	}
	safePath, err := sourcefile.NewPath(path)
	if err != nil {
		return Query{}, fmt.Errorf("%w: path: %w", ErrInvalidQuery, err)
	}
	tenantKey, err := tenant.ParseTenantID(tenantID)
	if err != nil {
		return Query{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidQuery, err)
	}
	if strings.TrimSpace(projectKey) == "" {
		return Query{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidQuery)
	}
	query := Query{tenantID: tenantKey, projectKey: projectKey, commit: commit, path: safePath}
	if caseFileID != "" {
		parsed, err := uuid.Parse(caseFileID)
		if err != nil {
			return Query{}, fmt.Errorf("%w: case file id: %w", ErrInvalidQuery, err)
		}
		query.caseFileID = parsed
	}
	return query, nil
}

func (q Query) TenantID() tenant.TenantID { return q.tenantID }
func (q Query) ProjectKey() string        { return q.projectKey }
func (q Query) Commit() string            { return q.commit }
func (q Query) Path() sourcefile.Path     { return q.path }
func (q Query) CaseFileID() uuid.UUID     { return q.caseFileID }
func (q Query) WithCaseFile() bool        { return q.caseFileID != uuid.Nil }
