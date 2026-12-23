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

func TestToolingUpdatedEvent(t *testing.T) {
	id := valueobjects.NewProjectID(uuid.New())
	evt := aggregates.NewToolingUpdated(id, testTime)

	assert.Equal(t, "project.tooling_updated", evt.EventName())
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.True(t, id.Equal(evt.ProjectID()))
}

func TestScopeUpdatedEvent(t *testing.T) {
	id := valueobjects.NewProjectID(uuid.New())
	evt := aggregates.NewScopeUpdated(id, testTime)

	assert.Equal(t, "project.scope_updated", evt.EventName())
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.True(t, id.Equal(evt.ProjectID()))
}

func TestDefaultBranchChangedEvent(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	evt := aggregates.NewDefaultBranchChanged(projectID, testTime)

	assert.Equal(t, aggregates.EventNameDefaultBranchChanged, evt.EventName())
	assert.Equal(t, "project.default_branch_changed", evt.EventName())
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.True(t, projectID.Equal(evt.ProjectID()))
}
