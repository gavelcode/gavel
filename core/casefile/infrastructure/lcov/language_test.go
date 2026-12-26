package lcov_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/infrastructure/lcov"
)

func TestLanguageOfKnowsTheModuleVariantsOfTypeScriptAndJavaScript(t *testing.T) {
	cases := map[string]string{
		"a.ts": "typescript", "a.tsx": "typescript", "a.mts": "typescript", "a.cts": "typescript",
		"a.js": "javascript", "a.jsx": "javascript", "a.mjs": "javascript", "a.cjs": "javascript",
	}
	for file, want := range cases {
		got, known := lcov.LanguageOf(file)

		assert.True(t, known, file)
		assert.Equal(t, want, got, file)
	}
}
