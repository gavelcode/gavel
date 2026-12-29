package api_test

import (
	"os"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/apps/server/internal/search/api"
	"github.com/usegavel/gavel/core/platform/userinterface/api/httpx"
)

type limitParameter struct {
	Name   string `yaml:"name"`
	Schema struct {
		Minimum int `yaml:"minimum"`
		Maximum int `yaml:"maximum"`
		Default int `yaml:"default"`
	} `yaml:"schema"`
}

type searchContract struct {
	Paths struct {
		Search struct {
			Get struct {
				Parameters []limitParameter `yaml:"parameters"`
			} `yaml:"get"`
		} `yaml:"/search"`
	} `yaml:"paths"`
}

func TestTheContractOfSearchSaysTheLimitTheCodeApplies(t *testing.T) {
	files, err := runfiles.New()
	require.NoError(t, err)
	path, err := files.Rlocation("_main/openapi/v1/search/search.yaml")
	require.NoError(t, err)
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	var contract searchContract
	require.NoError(t, yaml.Unmarshal(content, &contract))

	var limit limitParameter
	for _, parameter := range contract.Paths.Search.Get.Parameters {
		if parameter.Name == "limit" {
			limit = parameter
		}
	}

	require.Equal(t, "limit", limit.Name, "search declares its own limit parameter")
	assert.Equal(t, api.DefaultLimit, limit.Schema.Default)
	assert.Equal(t, httpx.MaxPageLimit, limit.Schema.Maximum)
	assert.Equal(t, 1, limit.Schema.Minimum)
}
