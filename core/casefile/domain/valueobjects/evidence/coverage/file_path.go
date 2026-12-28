package coverage

import (
	"path"
	"regexp"
	"strings"
)

var languageOfExtension = map[string]string{
	".go":    "go",
	".java":  "java",
	".kt":    "java",
	".py":    "python",
	".ts":    typescript,
	".tsx":   typescript,
	".mts":   typescript,
	".cts":   typescript,
	".js":    javascript,
	".jsx":   javascript,
	".mjs":   javascript,
	".cjs":   javascript,
	".rs":    "rust",
	".rb":    "ruby",
	".cpp":   "cpp",
	".cc":    "cpp",
	".c":     "c",
	".h":     "c",
	".cs":    "csharp",
	".swift": "swift",
}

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

type FilePath struct {
	slashed string
}

func NewFilePath(text string) FilePath {
	return FilePath{slashed: strings.ReplaceAll(text, `\`, "/")}
}

func (p FilePath) Language() Language {
	return NewLanguage(languageOfExtension[path.Ext(p.slashed)])
}

func (p FilePath) IsTestOrGenerated() bool {
	for _, pattern := range testOrGeneratedPaths {
		if pattern.MatchString(p.slashed) {
			return true
		}
	}
	return false
}
