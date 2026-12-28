package coverage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
)

func TestSourcePath_RecognisesWhatIsNotProductSourceByItsPath(t *testing.T) {
	for _, file := range []string{
		"a/a_test.go", "a/testdata/fixture.go", "a/testdata/x.go", "testdata/x.go", "a/api.gen.go", "a/api.pb.go", "a/api_gen.go",
		"a/test_refund.py", "test_refund.py", "a/refund_test.py", "a/conftest.py", "a/api_pb2.py", "a/api_pb2_grpc.py",
		"a/refund.test.ts", "a/refund.spec.tsx", "a/a.spec.ts", "a/x.test.mjs", "a/__tests__/x.ts", "a/refund.d.ts", "a/globals.d.ts", "a/v1.gen.ts", "a/v1.gen.tsx",
		"a/src/test/java/RefundTest.java", "a/RefundTests.kt", "a/RefundIT.java",
		"a/tests/refund.rs", "a/refund_test.rs", `a\a_test.go`,
	} {
		assert.True(t, coverage.NewSourcePath(file).IsTestOrGenerated(), file)
	}
}

func TestSourcePath_ProductSourceIsNot(t *testing.T) {
	for _, file := range []string{
		"a/a.go", "a/a.ts", "a/a.py", "a/Refund.java", "a/refund.rs", "a/latest.go", "a/contest.py", "a/tests.go", "a/src/main/java/A.java", "",
	} {
		assert.False(t, coverage.NewSourcePath(file).IsTestOrGenerated(), file)
	}
}
