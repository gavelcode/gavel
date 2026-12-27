package memory_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	"github.com/usegavel/gavel/core/pleading/pleadingtest"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestPleadingRepositoryKeepsTheContractOfEveryRepository(t *testing.T) {
	pleadingtest.RunRepositoryContract(t, func(*testing.T) pleadingtest.RepositorySubject {
		return pleadingtest.RepositorySubject{
			Repository:   memory.NewPleadingRepository(),
			TenantID:     pleadingtest.Tenant,
			NewProjectID: func() projectvo.ProjectID { return projectvo.NewProjectID(uuid.New()) },
		}
	})
}
