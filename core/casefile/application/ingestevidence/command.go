package ingestevidence

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type Command struct {
	tenantID   tenant.TenantID
	caseFileID casefilevo.CaseFileID
	evidences  []evidencedto.Evidence
}

func NewCommand(rawTenantID, rawCaseFileID string, evidences []evidencedto.Evidence) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(rawCaseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: case file id: %w", ErrInvalidCommand, err)
	}
	if len(evidences) == 0 {
		return Command{}, fmt.Errorf("%w: at least one evidence is required", ErrInvalidCommand)
	}
	copied := make([]evidencedto.Evidence, len(evidences))
	copy(copied, evidences)
	return Command{tenantID: tenantID, caseFileID: caseFileID, evidences: copied}, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) CaseFileID() casefilevo.CaseFileID { return c.caseFileID }

func (c Command) Evidences() []evidencedto.Evidence {
	copied := make([]evidencedto.Evidence, len(c.evidences))
	copy(copied, c.evidences)
	return copied
}
