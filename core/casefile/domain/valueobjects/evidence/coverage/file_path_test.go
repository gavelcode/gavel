package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestFilePathLanguage_KnowsTheModuleVariantsOfTypeScriptAndJavaScript(t *testing.T) {
	cases := map[string]string{
		"a.ts": "typescript", "a.tsx": "typescript", "a.mts": "typescript", "a.cts": "typescript",
		"a.js": "javascript", "a.jsx": "javascript", "a.mjs": "javascript", "a.cjs": "javascript",
	}
	for file, want := range cases {
		assert.Equal(t, want, coverage.NewFilePath(file).Language().String(), file)
	}
}

func TestFilePathLanguage_ComesFromTheExtension(t *testing.T) {
	assert.Equal(t, "go", coverage.NewFilePath("a/b.go").Language().String())
	assert.Equal(t, "typescript", coverage.NewFilePath("a/b.tsx").Language().String())
	assert.Equal(t, "python", coverage.NewFilePath("a/b.py").Language().String())
	assert.Equal(t, "java", coverage.NewFilePath("a/B.kt").Language().String())
	assert.Equal(t, "rust", coverage.NewFilePath("a/b.rs").Language().String())
}

func TestFilePathLanguage_AFileWithoutAKnownExtensionHasNoLanguage(t *testing.T) {
	assert.True(t, coverage.NewFilePath("a/run.sh").Language().IsZero())
	assert.True(t, coverage.NewFilePath("a/Makefile").Language().IsZero())
	assert.True(t, coverage.NewFilePath("").Language().IsZero())
}

func TestFilePath_RecognisesWhatIsNotProductSourceByItsPath(t *testing.T) {
	for _, file := range []string{
		"a/a_test.go", "a/testdata/fixture.go", "a/testdata/x.go", "testdata/x.go", "a/api.gen.go", "a/api.pb.go", "a/api_gen.go",
		"a/test_refund.py", "test_refund.py", "a/refund_test.py", "a/conftest.py", "a/api_pb2.py", "a/api_pb2_grpc.py",
		"a/refund.test.ts", "a/refund.spec.tsx", "a/a.spec.ts", "a/x.test.mjs", "a/__tests__/x.ts", "a/refund.d.ts", "a/globals.d.ts", "a/v1.gen.ts", "a/v1.gen.tsx",
		"a/src/test/java/RefundTest.java", "a/RefundTests.kt", "a/RefundIT.java",
		"a/tests/refund.rs", "a/refund_test.rs", "a/tests/common/mod.rs", "tests/support/certificates.rs", "a/tests/a/b/c.rs", `a\a_test.go`,
	} {
		assert.True(t, coverage.NewFilePath(file).IsTestOrGenerated(), file)
	}
}

func TestFilePath_ProductSourceIsNot(t *testing.T) {
	for _, file := range []string{
		"a/a.go", "a/a.ts", "a/a.py", "a/Refund.java", "a/refund.rs", "a/latest.go", "a/contest.py", "a/tests.go", "a/contests/x.rs", "a/tests/x.go", "a/src/tests.rs", "a/src/main/java/A.java", "",
	} {
		assert.False(t, coverage.NewFilePath(file).IsTestOrGenerated(), file)
	}
}
