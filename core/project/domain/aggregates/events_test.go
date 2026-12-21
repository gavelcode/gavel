package aggregates_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func TestArchitecturePolicyUpdatedEvent(t *testing.T) {
	id := valueobjects.NewProjectID(uuid.New())
	evt := aggregates.NewArchitecturePolicyUpdated(id, testTime)

	assert.Equal(t, aggregates.EventNameArchitecturePolicyUpdated, evt.EventName())
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.True(t, id.Equal(evt.ProjectID()))
}
