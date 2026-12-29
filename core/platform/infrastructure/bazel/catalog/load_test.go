package catalog_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/catalog"
)

func TestTheBundledCatalogListsTheToolsOfEachLanguage(t *testing.T) {
	assert.NotEmpty(t, catalog.Languages())
	assert.NotEmpty(t, catalog.ToolNamesForLanguage("go"), "the bundled catalog must list go tools")
	assert.NotEmpty(t, catalog.ToolNamesForLanguage("rust"), "the bundled catalog must list rust tools")
}

func TestTheCatalogLoadsLazilyWhenNoneWasSet(t *testing.T) {
	catalog.SetCatalog(nil)

	assert.NotEmpty(t, catalog.Languages())
}

func TestGolangciLintDeclaresNoBuildFlags(t *testing.T) {
	aspect, ok := catalog.AspectFor("go", "golangci-lint", nil)

	require.True(t, ok)
	assert.Empty(t, aspect.BuildFlags, "golangci-lint resolves stdlib archives from the GoStdLib provider and needs no build setting")
}

func TestTheBundledCatalogResolvesDddcheckAndNocomments(t *testing.T) {
	ddd, ok := catalog.AspectFor("go", "dddcheck", nil)
	require.True(t, ok)
	assert.Equal(t, "go_dddcheck_submission_aspect", ddd.Name)

	common, ok := catalog.AspectFor(catalog.CommonTooling, "nocomments", nil)
	require.True(t, ok)
	assert.Equal(t, "@gavel_tools//lint/aspects:defs.bzl%nocomments_submission_aspect", common.Path)
}
