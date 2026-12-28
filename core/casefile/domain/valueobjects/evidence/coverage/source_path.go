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

type SourcePath struct {
	slashed string
}

func NewSourcePath(path string) SourcePath {
	return SourcePath{slashed: strings.ReplaceAll(path, `\`, "/")}
}

func (p SourcePath) IsTestOrGenerated() bool {
	for _, pattern := range testOrGeneratedPaths {
		if pattern.MatchString(p.slashed) {
			return true
		}
	}
	return false
}
