package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestLanguageOfFile_KnowsTheModuleVariantsOfTypeScriptAndJavaScript(t *testing.T) {
	cases := map[string]string{
		"a.ts": "typescript", "a.tsx": "typescript", "a.mts": "typescript", "a.cts": "typescript",
		"a.js": "javascript", "a.jsx": "javascript", "a.mjs": "javascript", "a.cjs": "javascript",
	}
	for file, want := range cases {
		assert.Equal(t, want, coverage.LanguageOfFile(file).String(), file)
	}
}

func TestLanguageOfFile_ComesFromTheExtension(t *testing.T) {
	assert.Equal(t, "go", coverage.LanguageOfFile("a/b.go").String())
	assert.Equal(t, "typescript", coverage.LanguageOfFile("a/b.tsx").String())
	assert.Equal(t, "python", coverage.LanguageOfFile("a/b.py").String())
	assert.Equal(t, "java", coverage.LanguageOfFile("a/B.kt").String())
	assert.Equal(t, "rust", coverage.LanguageOfFile("a/b.rs").String())
}

func TestLanguageOfFile_AFileWithoutAKnownExtensionHasNoLanguage(t *testing.T) {
	assert.True(t, coverage.LanguageOfFile("a/run.sh").IsZero())
	assert.True(t, coverage.LanguageOfFile("a/Makefile").IsZero())
	assert.True(t, coverage.LanguageOfFile("").IsZero())
}
