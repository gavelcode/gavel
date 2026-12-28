package coverage

import (
	"regexp"
	"strings"
)

var testOrGeneratedPaths = []*regexp.Regexp{
	regexp.MustCompile(`_test\.go$`),
	regexp.MustCompile(`(^|/)testdata/`),
	regexp.MustCompile(`\.gen\.(go|ts|tsx)$`),
	regexp.MustCompile(`\.pb\.go$`),
	regexp.MustCompile(`_gen\.go$`),
	regexp.MustCompile(`(^|/)test_[^/]*\.py$`),
	regexp.MustCompile(`_test\.py$`),
	regexp.MustCompile(`(^|/)conftest\.py$`),
	regexp.MustCompile(`_pb2(_grpc)?\.py$`),
	regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$`),
	regexp.MustCompile(`(^|/)__tests__/`),
	regexp.MustCompile(`\.d\.ts$`),
	regexp.MustCompile(`(^|/)src/test/`),
	regexp.MustCompile(`(Test|Tests|IT)\.(java|kt)$`),
	regexp.MustCompile(`(^|/)tests/[^/]*\.rs$`),
	regexp.MustCompile(`_test\.rs$`),
}

func IsTestOrGenerated(path string) bool {
	slashed := strings.ReplaceAll(path, `\`, "/")
	for _, pattern := range testOrGeneratedPaths {
		if pattern.MatchString(slashed) {
			return true
		}
	}
	return false
}
