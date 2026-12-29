package project_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestDefaultBranchChangedEvent(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	evt := projectagg.NewDefaultBranchChanged(projectID, testTime)

	assert.Equal(t, projectagg.EventNameDefaultBranchChanged, evt.EventName())
	assert.Equal(t, "project.default_branch_changed", evt.EventName())
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.True(t, projectID.Equal(evt.ProjectID()))
}

func TestRegisteredEvent(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	key := projecttest.Key(t, "core")
	evt := projectagg.NewRegistered(projectID, testTenant, key, testTime)

	assert.Equal(t, projectagg.EventNameRegistered, evt.EventName())
	assert.Equal(t, "project.registered", evt.EventName())
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.True(t, projectID.Equal(evt.ProjectID()))
	assert.True(t, testTenant.Equal(evt.TenantID()))
	assert.Equal(t, "core", evt.Key().String())
}
