package sarif_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

func TestParseMinimalSARIF(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "minimal.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 1)

	first := findings[0]
	assert.Equal(t, "NP_NULL_ON_SOME_PATH", first.RuleID)
	assert.Equal(t, finding.SeverityError, first.Severity)
	assert.Equal(t, "src/main/java/Foo.java", first.FilePath)
	assert.Equal(t, 42, first.Line)
	assert.Equal(t, "Possible null dereference", first.Message)
	assert.Equal(t, "spotbugs", first.Driver)
}

func TestParseMultipleRuns(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "multi_run.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 3)

	assert.Equal(t, "NP_NULL", findings[0].RuleID)
	assert.Equal(t, finding.SeverityError, findings[0].Severity)

	assert.Equal(t, "UnusedLocalVariable", findings[1].RuleID)
	assert.Equal(t, finding.SeverityWarning, findings[1].Severity)

	assert.Equal(t, "EmptyCatchBlock", findings[2].RuleID)
	assert.Equal(t, finding.SeverityNote, findings[2].Severity)
}

func TestParsePartialFingerprintsOverrideComputed(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "partial_fingerprints.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "abc123stablehash", findings[0].ToolFingerprint)
}

func TestParsePicksFingerprintAtLexicographicallySmallestKey(t *testing.T) {
	parser := sarif.NewParser()

	for iter := range 50 {
		findings, err := parser.Parse(context.Background(), readFixture(t, "multiple_fingerprints.sarif.json"))
		require.NoError(t, err)
		require.Len(t, findings, 1)
		assert.Equal(t,
			"expected-stable-value",
			findings[0].ToolFingerprint,
			"iteration %d: fingerprint must come from the lexicographically smallest key", iter)
	}
}

func TestParseRuleLevelFallback(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "rule_level_fallback.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 2)
	assert.Equal(t, finding.SeverityError, findings[0].Severity)
	assert.Equal(t, finding.SeverityNote, findings[1].Severity)
}

func TestParseEmptyDataReturnsNil(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), nil)

	require.NoError(t, err)
	assert.Nil(t, findings)
}

func TestParseEmptyRunsReturnsNil(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "empty_runs.sarif.json"))

	require.NoError(t, err)
	assert.Nil(t, findings)
}

func TestParseNoLocationsFallsBackToUnknown(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "no_locations.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "unknown", findings[0].FilePath)
	assert.Equal(t, 0, findings[0].Line)
}

func TestParseInvalidJSONRejected(t *testing.T) {
	parser := sarif.NewParser()
	_, err := parser.Parse(context.Background(), readFixture(t, "invalid.sarif.json"))

	require.Error(t, err)
	assert.ErrorIs(t, err, sarif.ErrDecodeSARIF)
}

func TestParseMissingRuleIDRejected(t *testing.T) {
	parser := sarif.NewParser()
	_, err := parser.Parse(context.Background(), readFixture(t, "missing_rule_id.sarif.json"))

	require.Error(t, err)
	assert.ErrorIs(t, err, sarif.ErrInvalidResult)
}

func TestParseSandboxPathsNormalized(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "sandbox_paths.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "internal/domain/order/order.go", findings[0].FilePath)
	assert.Equal(t, 96, findings[0].Line)
}

func TestParseFileURIPathsNormalized(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "file_uri_paths.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "src/main/java/com/example/Foo.java", findings[0].FilePath)
	assert.Equal(t, 10, findings[0].Line)
}

func TestParseSandboxPathFingerprintMatchesCleanPath(t *testing.T) {
	parser := sarif.NewParser()

	sandboxData := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"../../../../execroot/_main/internal/order.go"},"region":{"startLine":10}}}]}]}]}`)
	cleanData := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"internal/order.go"},"region":{"startLine":10}}}]}]}]}`)

	sandbox, err := parser.Parse(context.Background(), sandboxData)
	require.NoError(t, err)
	clean, err := parser.Parse(context.Background(), cleanData)
	require.NoError(t, err)

	require.Len(t, sandbox, 1)
	require.Len(t, clean, 1)
	assert.Equal(t, identityOf(clean[0]), identityOf(sandbox[0]))
}

func eslintSARIF(uri string) []byte {
	return []byte(fmt.Sprintf(`{"runs":[{"tool":{"driver":{"name":"eslint"}},"results":[{"ruleId":"no-var","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":%q},"region":{"startLine":3}}}]}]}]}`, uri))
}

func parseSingleFilePath(t *testing.T, uri string) string {
	t.Helper()
	findings, err := sarif.NewParser().Parse(context.Background(), eslintSARIF(uri))
	require.NoError(t, err)
	require.Len(t, findings, 1)
	return findings[0].FilePath
}

func TestParseBazelBinSandboxPathsNormalized(t *testing.T) {
	uri := "/home/ci/.cache/bazel/_bazel_ci/3af1f1e1/sandbox/linux-sandbox/6/execroot/_main/bazel-out/k8-fastbuild/bin/apps/web/src/shared/ui/Disclosure.tsx"

	assert.Equal(t, "apps/web/src/shared/ui/Disclosure.tsx", parseSingleFilePath(t, uri))
}

func TestParseBazelBinRelativePathsNormalized(t *testing.T) {
	uri := "bazel-out/darwin_arm64-opt-exec-ST-dfcdc739e953/bin/apps/web/src/main.ts"

	assert.Equal(t, "apps/web/src/main.ts", parseSingleFilePath(t, uri))
}

func TestParseBazelBinPathFingerprintIsPlatformIndependent(t *testing.T) {
	parser := sarif.NewParser()
	uris := []string{
		"/home/ci/.cache/bazel/_bazel_ci/3af1f1e1/sandbox/linux-sandbox/6/execroot/_main/bazel-out/k8-fastbuild/bin/apps/web/src/shared/ui/Disclosure.tsx",
		"/private/var/tmp/_bazel_dev/3af1f1e1/sandbox/darwin-sandbox/6/execroot/_main/bazel-out/darwin_arm64-fastbuild/bin/apps/web/src/shared/ui/Disclosure.tsx",
		"apps/web/src/shared/ui/Disclosure.tsx",
	}

	fingerprints := make([]string, 0, len(uris))
	for _, uri := range uris {
		findings, err := parser.Parse(context.Background(), eslintSARIF(uri))
		require.NoError(t, err)
		require.Len(t, findings, 1)
		fingerprints = append(fingerprints, identityOf(findings[0]))
	}

	assert.Equal(t, fingerprints[2], fingerprints[0])
	assert.Equal(t, fingerprints[2], fingerprints[1])
}

func TestParseBazelOutPathsOutsideBinUnchanged(t *testing.T) {
	for _, uri := range []string{
		"bazel-out/k8-fastbuild/testlogs/x/test.log",
		"docs/bazel-out/k8-fastbuild/bin/notes.ts",
		"bazel-out/k8-fastbuild/bin/",
	} {
		t.Run(uri, func(t *testing.T) {
			assert.Equal(t, uri, parseSingleFilePath(t, uri))
		})
	}
}

func TestParseCleanPathUnchanged(t *testing.T) {
	parser := sarif.NewParser()
	findings, err := parser.Parse(context.Background(), readFixture(t, "minimal.sarif.json"))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "src/main/java/Foo.java", findings[0].FilePath)
}

func TestParseComputedFingerprintIsDeterministic(t *testing.T) {
	parser := sarif.NewParser()
	data := readFixture(t, "minimal.sarif.json")

	first, err := parser.Parse(context.Background(), data)
	require.NoError(t, err)
	second, err := parser.Parse(context.Background(), data)
	require.NoError(t, err)

	require.Len(t, first, 1)
	require.Len(t, second, 1)
	assert.Equal(t, first[0], second[0])
}

func TestParseContentBasedFingerprintStableAcrossLineShifts(t *testing.T) {
	src := &fakeSourceReader{lines: map[string]map[int]string{
		"internal/order.go": {10: "func (o *Order) Total() Money {", 8: "func (o *Order) Total() Money {"},
	}}
	parser := sarif.NewParser(sarif.WithSourceReader(src))

	atLine10 := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"unchecked"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"internal/order.go"},"region":{"startLine":10}}}]}]}]}`)
	atLine8 := []byte(`{"runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[{"ruleId":"errcheck","level":"error","message":{"text":"unchecked"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"internal/order.go"},"region":{"startLine":8}}}]}]}]}`)

	shifted10, err := parser.Parse(context.Background(), atLine10)
	require.NoError(t, err)
	shifted8, err := parser.Parse(context.Background(), atLine8)
	require.NoError(t, err)

	require.Len(t, shifted10, 1)
	require.Len(t, shifted8, 1)
	assert.Equal(t, "func (o *Order) Total() Money {", shifted10[0].LineText)
	assert.Equal(t, shifted10[0].LineText, shifted8[0].LineText)
	assert.Equal(t, identityOf(shifted10[0]), identityOf(shifted8[0]), "same content at different lines must produce same fingerprint")
}

func TestParseContentBasedFingerprintDiffersForDifferentContent(t *testing.T) {
	src := &fakeSourceReader{lines: map[string]map[int]string{
		"file.go": {10: "func Foo() {", 20: "func Bar() {"},
	}}
	parser := sarif.NewParser(sarif.WithSourceReader(src))

	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[
		{"ruleId":"rule1","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]},
		{"ruleId":"rule1","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":20}}}]}
	]}]}`)

	findings, err := parser.Parse(context.Background(), data)
	require.NoError(t, err)
	require.Len(t, findings, 2)
	assert.NotEqual(t, identityOf(findings[0]), identityOf(findings[1]), "different content must produce different fingerprints")
}

func TestParseFallsBackToLineNumberWithoutSourceReader(t *testing.T) {
	parserWithout := sarif.NewParser()
	parserWith := sarif.NewParser(sarif.WithSourceReader(&fakeSourceReader{lines: map[string]map[int]string{}}))

	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"rule1","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]}]}]}`)

	without, err := parserWithout.Parse(context.Background(), data)
	require.NoError(t, err)
	withReader, err := parserWith.Parse(context.Background(), data)
	require.NoError(t, err)

	require.Len(t, without, 1)
	require.Len(t, withReader, 1)
	assert.Equal(t, without[0], withReader[0], "empty source reader must fall back to the line number")
	assert.Empty(t, withReader[0].LineText)
}

func TestParseRuleWithEmptyIDIsSkipped(t *testing.T) {
	parser := sarif.NewParser()
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint","rules":[{"id":"","defaultConfiguration":{"level":"error"}},{"id":"rule1","defaultConfiguration":{"level":"note"}}]}},"results":[{"ruleId":"rule1","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":1}}}]}]}]}`)

	findings, err := parser.Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, finding.SeverityNote, findings[0].Severity)
}

func TestParseUnknownLevelDefaultsToWarning(t *testing.T) {
	parser := sarif.NewParser()
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"rule1","level":"critical","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":1}}}]}]}]}`)

	findings, err := parser.Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, finding.SeverityWarning, findings[0].Severity)
}

func TestParseEmptyLocationURIFallsBackToUnknown(t *testing.T) {
	parser := sarif.NewParser()
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"rule1","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":""},"region":{"startLine":5}}}]}]}]}`)

	findings, err := parser.Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "unknown", findings[0].FilePath)
	assert.Equal(t, 5, findings[0].Line)
}

func TestParseSourceReaderReturnsEmptyContentFallsBackToLineHash(t *testing.T) {
	src := &fakeSourceReader{lines: map[string]map[int]string{
		"file.go": {10: ""},
	}}
	parser := sarif.NewParser(sarif.WithSourceReader(src))

	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"rule1","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]}]}]}`)

	findings, err := parser.Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Empty(t, findings[0].LineText)
}

func TestParseFingerprintMapWithAllEmptyValues(t *testing.T) {
	parser := sarif.NewParser()
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"rule1","level":"error","message":{"text":"msg"},"fingerprints":{"key1":"","key2":""},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":1}}}]}]}]}`)

	findings, err := parser.Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Empty(t, findings[0].ToolFingerprint)
}

func identityOf(parsed parsefindings.Parsed) string {
	return finding.IdentityOf(parsed.Driver, parsed.RuleID, parsed.FilePath, finding.PlaceOf(parsed.Line, parsed.LineText, parsed.ToolFingerprint)).Value()
}

type fakeSourceReader struct {
	lines map[string]map[int]string
}

func (f *fakeSourceReader) ReadLine(filePath string, line int) (string, error) {
	fileLines, ok := f.lines[filePath]
	if !ok {
		return "", fmt.Errorf("file %s: %w", filePath, fs.ErrNotExist)
	}
	content, ok := fileLines[line]
	if !ok {
		return "", fmt.Errorf("line %d of %s: %w", line, filePath, sarif.ErrNoSuchLine)
	}
	return content, nil
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return data
}

func TestParseReportsTheLineTextAndNotTheFingerprintOfAFindingTheToolDoesNotFingerprint(t *testing.T) {
	src := &fakeSourceReader{lines: map[string]map[int]string{"file.go": {10: "x := 42"}}}
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"mnd","level":"error","message":{"text":"magic"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]}]}]}`)

	findings, err := sarif.NewParser(sarif.WithSourceReader(src)).Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, "lint", findings[0].Driver)
	assert.Equal(t, "x := 42", findings[0].LineText)
	assert.Empty(t, findings[0].ToolFingerprint)
}

func TestParseReportsEveryRepetitionWithoutNumberingThem(t *testing.T) {
	data := []byte(`{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[
		{"ruleId":"mnd","message":{"text":"a"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]},
		{"ruleId":"mnd","message":{"text":"a"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]}]}]}`)

	findings, err := sarif.NewParser().Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 2)
	assert.Equal(t, findings[0], findings[1])
}

type failingSourceReader struct{ err error }

func (f failingSourceReader) ReadLine(string, int) (string, error) { return "", f.err }

const oneFindingAt = `{"runs":[{"tool":{"driver":{"name":"lint"}},"results":[{"ruleId":"mnd","message":{"text":"magic"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"file.go"},"region":{"startLine":10}}}]}]}]}`

func TestParseEndsWithAnErrorWhenTheLineCannotBeReadForAReasonOtherThanNotExisting(t *testing.T) {
	parser := sarif.NewParser(sarif.WithSourceReader(failingSourceReader{err: fs.ErrPermission}))

	findings, err := parser.Parse(context.Background(), []byte(oneFindingAt))

	require.ErrorIs(t, err, fs.ErrPermission)
	assert.Contains(t, err.Error(), "file.go")
	assert.Empty(t, findings)
}

func TestParseFallsBackToTheLineNumberWhenTheFileIsNotInTheWorkspace(t *testing.T) {
	parser := sarif.NewParser(sarif.WithSourceReader(failingSourceReader{err: fs.ErrNotExist}))

	findings, err := parser.Parse(context.Background(), []byte(oneFindingAt))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Empty(t, findings[0].LineText)
}

func TestParseFallsBackToTheLineNumberWhenTheFileHasNoSuchLine(t *testing.T) {
	parser := sarif.NewParser(sarif.WithSourceReader(failingSourceReader{err: sarif.ErrNoSuchLine}))

	findings, err := parser.Parse(context.Background(), []byte(oneFindingAt))

	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Empty(t, findings[0].LineText)
}

func TestParseDecodesTheEscapesOfTheURIOfAFile(t *testing.T) {
	cases := map[string]string{
		"app/caf%C3%A9.go":                       "app/café.go",
		"app/my%20file.go":                       "app/my file.go",
		"file:///ws/execroot/_main/app/a%20b.go": "app/a b.go",
		"app/100%.go":                            "app/100%.go",
		"app/50%zz.go":                           "app/50%zz.go",
		"app/a%20b%zz.go":                        "app/a b%zz.go",
		"app/plain+plus.go":                      "app/plain+plus.go",
	}
	for uri, want := range cases {
		t.Run(uri, func(t *testing.T) {
			assert.Equal(t, want, parseSingleFilePath(t, uri))
		})
	}
}

func resultOfKind(kind string) []byte {
	field := ""
	if kind != "" {
		field = `"kind":"` + kind + `",`
	}
	return []byte(`{"runs":[{"tool":{"driver":{"name":"eslint"}},"results":[{` + field + `"ruleId":"no-var","level":"error","message":{"text":"msg"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a.js"},"region":{"startLine":3}}}]}]}]}`)
}

func TestParseAResultThatPassedOrDoesNotApplyIsNotAFinding(t *testing.T) {
	for _, kind := range []string{"pass", "notApplicable"} {
		findings, err := sarif.NewParser().Parse(context.Background(), resultOfKind(kind))

		require.NoError(t, err, kind)
		assert.Empty(t, findings, kind)
	}
}

func TestParseTheOtherKindsOfResultStayFindings(t *testing.T) {
	for _, kind := range []string{"", "fail", "review", "open", "informational"} {
		findings, err := sarif.NewParser().Parse(context.Background(), resultOfKind(kind))

		require.NoError(t, err, kind)
		assert.Len(t, findings, 1, kind)
	}
}

func TestParseCarriesTheColumnOfTheRegion(t *testing.T) {
	data := []byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"lint"}},"results":[
{"ruleId":"r","level":"warning","message":{"text":"m"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a.go"},"region":{"startLine":4,"startColumn":7}}}]},
{"ruleId":"r","level":"warning","message":{"text":"m"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a.go"},"region":{"startLine":4}}}]}]}]}`)

	findings, err := sarif.NewParser().Parse(context.Background(), data)

	require.NoError(t, err)
	require.Len(t, findings, 2)
	assert.Equal(t, 7, findings[0].Column)
	assert.Equal(t, 0, findings[1].Column)
}
