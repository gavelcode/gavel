package api_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	projectgetbykey "github.com/usegavel/gavel/core/project/application/getbykey"
	project "github.com/usegavel/gavel/core/project/userinterface/api"
)

func TestProjectDetailFromView_NilLanguagesSerializesAsEmptyArray(t *testing.T) {
	view := &projectgetbykey.ProjectDetail{
		ID:            "00000000-0000-0000-0000-000000000001",
		Key:           "core",
		Name:          "Core",
		DefaultBranch: "main",
		Languages:     nil,
	}

	detail := project.ProjectDetailFromView(view)

	data, err := json.Marshal(detail)
	require.NoError(t, err)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(data, &raw))

	langs, ok := raw["languages"]
	require.True(t, ok, "languages field must be present")
	assert.NotNil(t, langs, "languages must not serialize as null")

	arr, ok := langs.([]any)
	require.True(t, ok, "languages must be an array")
	assert.Empty(t, arr, "languages must be empty when input is nil")
}
