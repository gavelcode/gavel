package runner

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAspectNameOfEndsWhereTheParametersBegin(t *testing.T) {
	tests := map[string]string{
		"//tools:lint.bzl%lint_aspect":                  "lint_aspect",
		`//tools:lint.bzl%lint_aspect[strict="true"]`:   "lint_aspect",
		`@gavel//a:defs.bzl%lint_a[level="x",mode="y"]`: "lint_a",
		`//tools:lint.bzl%lint_aspect[path="a%b[0]"]`:   "lint_aspect",
		"//tools:lint.bzl":                              "",
	}
	for label, want := range tests {
		assert.Equal(t, want, aspectNameOf(label), label)
	}
}

func TestAFileReportedByAnAspectWithParametersBelongsToTheBridgeThatNamesItWithout(t *testing.T) {
	file := reportedFile{name: "a.sarif", aspects: []string{aspectNameOf(`//tools:lint.bzl%lint_aspect[strict="true"]`)}}

	assert.True(t, file.belongsTo(aspectNameOf("//tools:lint.bzl%lint_aspect"), ".sarif"))
}
