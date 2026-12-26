package resolve

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type stubRepo struct {
	pleading pleadingagg.Pleading
	findErr  error
}

func (s *stubRepo) Save(_ context.Context, _ pleadingagg.Pleading) error { return nil }
func (s *stubRepo) FindByID(_ context.Context, _ tenant.TenantID, _ pleadingvo.PleadingID) (pleadingagg.Pleading, error) {
	if s.findErr != nil {
		return pleadingagg.Pleading{}, s.findErr
	}
	return s.pleading, nil
}

func TestExecuteInvalidOutcomeStatus(t *testing.T) {
	projectID := projectvo.NewProjectID(uuid.New())
	pleading, err := pleadingagg.FilePleading(tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222")), projectID, 1, "title", "alice", "src", "dst", "sha")
	require.NoError(t, err)

	handler := &Handler{pleadings: &stubRepo{pleading: pleading}}

	cmd := Command{
		tenantID:   pleading.TenantID(),
		pleadingID: pleading.ID(),
		outcome:    "bogus",
	}

	_, err = handler.Execute(context.Background(), cmd)
	assert.Error(t, err)
}

func TestApplyTransitionUnsupportedStatus(t *testing.T) {
	projectID := projectvo.NewProjectID(uuid.New())
	pleading, err := pleadingagg.FilePleading(tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222")), projectID, 1, "title", "alice", "src", "dst", "sha")
	require.NoError(t, err)

	err = applyTransition(&pleading, pleadingvo.StatusOpen, time.Now())
	assert.Error(t, err)
	assert.ErrorIs(t, err, pleadingagg.ErrInvalidTransition)
}
