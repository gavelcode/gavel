package v1integration

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func declaredStatuses(t *testing.T) map[string]map[string]bool {
	t.Helper()
	rf, err := runfiles.New()
	require.NoError(t, err)
	dir, err := rf.Rlocation("_main/openapi/v1")
	require.NoError(t, err)

	docs := map[string]map[string]any{}
	load := func(name string) map[string]any {
		if doc, ok := docs[name]; ok {
			return doc
		}
		var doc map[string]any
		require.NoError(t, yaml.Unmarshal(readContract(t, filepath.Join(dir, name)), &doc))
		docs[name] = doc
		return doc
	}
	paths, ok := load("openapi.yaml")["paths"].(map[string]any)
	require.True(t, ok)

	out := map[string]map[string]bool{}
	for path, item := range paths {
		resolved := resolvePathItem(t, load, item)
		_, pathParameters := resolved["parameters"].([]any)
		for _, method := range []string{"get", "post", "put", "patch", "delete"} {
			operation, ok := resolved[method].(map[string]any)
			if !ok {
				continue
			}
			statuses := map[string]bool{}
			responses, _ := operation["responses"].(map[string]any)
			for status := range responses {
				statuses[status] = true
			}
			_, ownParameters := operation["parameters"].([]any)
			if pathParameters || ownParameters || operation["requestBody"] != nil {
				statuses["input"] = true
			}
			out[strings.ToUpper(method)+" "+path] = statuses
		}
	}
	return out
}

func statusesOfTheTable(permission level) []string {
	var statuses []string
	if permission != open {
		statuses = append(statuses, "401")
	}
	if permission != open && permission != authenticated {
		statuses = append(statuses, "403")
	}
	return statuses
}

func TestTheContractDeclaresTheRefusalsOfThePermissionTable(t *testing.T) {
	declared := declaredStatuses(t)

	var missing []string
	for route, permission := range routePermissions {
		statuses, found := declared[route]
		if !found {
			missing = append(missing, route+" is not in the contract")
			continue
		}
		for _, status := range statusesOfTheTable(permission) {
			if !statuses[status] {
				missing = append(missing, route+" does not declare "+status)
			}
		}
		if statuses["input"] && !statuses["400"] {
			missing = append(missing, route+" takes input and does not declare 400")
		}
	}
	sort.Strings(missing)

	assert.Empty(t, missing, "the contract declares what the API answers: add these responses to openapi/v1 (%d)", len(missing))
}
