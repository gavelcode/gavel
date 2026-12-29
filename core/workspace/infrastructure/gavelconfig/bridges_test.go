package gavelconfig_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/infrastructure/gavelconfig"
)

func bridgesConfig(bridges string) []byte {
	return []byte(`
name: my-monorepo
projects:
  - name: payments
    pattern: //payments/...
    tooling:
      go: [golangci-lint]
    bridges:
` + bridges)
}

func TestParseShouldProduceProjectWithBridges(t *testing.T) {
	config, err := gavelconfig.Parse(bridgesConfig(`
      - name: shellcheck
        aspect: //tools/lint:shellcheck.bzl%shellcheck_gavel
        sarif_suffix: .shellcheck.sarif
        build_flags: ["--some=flag"]
      - name: todo
        aspect: //tools/lint:todo.bzl%todo_gavel
        sarif_suffix: .todo.sarif
`))

	require.NoError(t, err)
	bridges := only(t, config).Plan().Bridges()
	require.Len(t, bridges, 2)
	assert.Equal(t, "shellcheck", bridges[0].Name())
	assert.Equal(t, "//tools/lint:shellcheck.bzl%shellcheck_gavel", bridges[0].Aspect())
	assert.Equal(t, ".shellcheck.sarif", bridges[0].SARIFSuffix())
	assert.Equal(t, []string{"--some=flag"}, bridges[0].BuildFlags())
	assert.Empty(t, bridges[1].BuildFlags())
}

func TestParseShouldRejectInvalidBridges(t *testing.T) {
	tests := []struct {
		name    string
		bridges string
		message string
	}{
		{
			name:    "shouldRejectMissingName",
			bridges: "      - {aspect: '//t:a.bzl%a', sarif_suffix: .a.sarif}",
			message: "name",
		},
		{
			name:    "shouldRejectMissingAspect",
			bridges: "      - {name: a, sarif_suffix: .a.sarif}",
			message: "aspect",
		},
		{
			name:    "shouldRejectMissingSuffix",
			bridges: "      - {name: a, aspect: '//t:a.bzl%a'}",
			message: "sarif_suffix",
		},
		{
			name:    "shouldRejectMalformedLabel",
			bridges: "      - {name: a, aspect: '//t:a.bzl', sarif_suffix: .a.sarif}",
			message: "%",
		},
		{
			name:    "shouldRejectSuffixNotEndingInSarif",
			bridges: "      - {name: a, aspect: '//t:a.bzl%a', sarif_suffix: .a.json}",
			message: ".sarif",
		},
		{
			name: "shouldRejectDuplicateNames",
			bridges: `      - {name: a, aspect: '//t:a.bzl%a', sarif_suffix: .a.sarif}
      - {name: a, aspect: '//t:b.bzl%b', sarif_suffix: .b.sarif}`,
			message: "duplicate",
		},
		{
			name:    "shouldRejectClashWithCatalogToolOfTheProject",
			bridges: "      - {name: golangci-lint, aspect: '//t:a.bzl%a', sarif_suffix: .a.sarif}",
			message: "golangci-lint",
		},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := gavelconfig.Parse(bridgesConfig(tcase.bridges))

			require.Error(t, err)
			require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
			assert.Contains(t, err.Error(), "bridges[")
			assert.Contains(t, err.Error(), tcase.message)
		})
	}
}

func TestParseShouldRejectUnknownBridgeField(t *testing.T) {
	_, err := gavelconfig.Parse(bridgesConfig("      - {name: a, aspect: '//t:a.bzl%a', sarif_suffix: .a.sarif, nope: 1}"))

	require.Error(t, err)
}

func twoProjectsConfig(first, second string) []byte {
	return []byte(`
name: my-monorepo
projects:
  - name: one
    pattern: //one/...
    tooling:
      go: [golangci-lint]
    bridges:
      - ` + first + `
  - name: two
    pattern: //two/...
    tooling:
      go: [golangci-lint]
    bridges:
      - ` + second + `
`)
}

func TestParseShouldRejectOneBridgeNameGivenToTwoAspectsInTwoProjects(t *testing.T) {
	_, err := gavelconfig.Parse(twoProjectsConfig(
		"{name: shared, aspect: '//t:one.bzl%one', sarif_suffix: .shared.sarif}",
		"{name: shared, aspect: '//t:two.bzl%two', sarif_suffix: .shared.sarif}"))

	require.ErrorIs(t, err, loaddeclaration.ErrInvalidDeclaration)
	assert.Contains(t, err.Error(), `bridge "shared" is declared with different aspects or build_flags in different projects`)
}

func TestParseShouldAcceptTheSameBridgeInTwoProjects(t *testing.T) {
	same := "{name: shared, aspect: '//t:one.bzl%one', sarif_suffix: .shared.sarif}"

	_, err := gavelconfig.Parse(twoProjectsConfig(same, same))

	require.NoError(t, err)
}
