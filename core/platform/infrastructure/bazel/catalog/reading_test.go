package catalog_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
)

func TestAttributesReading(t *testing.T) {
	srcs := []string{"srcs"}
	everywhere := []string{"srcs", "data", "compile_data"}
	cases := map[string]struct {
		selection map[string][]string
		file      string
		want      []string
	}{
		"a go file with a go tool":                   {map[string][]string{"go": {"golangci-lint"}}, "core/a.go", srcs},
		"a go file with only a rust tool":            {map[string][]string{"rust": {"clippy"}}, "core/a.go", nil},
		"a go file with a go language without tools": {map[string][]string{"go": {}}, "core/a.go", nil},
		"a python file":                              {map[string][]string{"python": {"ruff"}}, "a.py", srcs},
		"a java file":                                {map[string][]string{"java": {"pmd"}}, "A.java", srcs},
		"a kotlin file with java":                    {map[string][]string{"java": {"pmd"}}, "A.kt", nil},
		"a rust file":                                {map[string][]string{"rust": {"clippy"}}, "a.rs", srcs},
		"a ts file":                                  {map[string][]string{"typescript": {"eslint"}}, "a.ts", srcs},
		"a tsx file":                                 {map[string][]string{"typescript": {"eslint"}}, "a.tsx", srcs},
		"a js file with typescript":                  {map[string][]string{"typescript": {"eslint"}}, "eslint.config.js", nil},
		"an mts file with typescript":                {map[string][]string{"typescript": {"eslint"}}, "a.mts", nil},
		"an uppercase extension":                     {map[string][]string{"go": {"golangci-lint"}}, "A.GO", srcs},
		"any file with a common tool":                {map[string][]string{"common": {"nocomments"}}, "schema.sql", everywhere},
		"a go file with go and a common tool":        {map[string][]string{"go": {"golangci-lint"}, "common": {"nocomments"}}, "a.go", everywhere},
		"a sql file with go and a common tool":       {map[string][]string{"go": {"golangci-lint"}, "common": {"nocomments"}}, "a.sql", everywhere},
		"a language that nobody knows":               {map[string][]string{"cobol": {"x"}}, "a.cob", nil},
		"no tooling declared":                        {nil, "a.go", srcs},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.want, catalog.AttributesReading(each.selection, each.file))
		})
	}
}
