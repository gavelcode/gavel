package file

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type stubRepo struct{}

func (s *stubRepo) Save(_ context.Context, _ pleadingagg.Pleading) error { return nil }
func (s *stubRepo) FindByID(_ context.Context, _ tenant.TenantID, _ pleadingvo.PleadingID) (pleadingagg.Pleading, error) {
	return pleadingagg.Pleading{}, nil
}

func TestExecuteFilePleadingDomainValidationError(t *testing.T) {
	handler := &Handler{pleadings: &stubRepo{}}

	cmd := Command{
		tenantID:     tenant.NewTenantID(uuid.New()),
		projectID:    projectvo.NewProjectID(uuid.New()),
		number:       -1,
		title:        "title",
		sourceBranch: "src",
		targetBranch: "dst",
		commitSHA:    "sha",
	}

	_, err := handler.Execute(context.Background(), cmd)
	assert.Error(t, err)
}
