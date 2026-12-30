package promises_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/tools/promises"
)

func goTest(lines ...string) string {
	return "=== RUN   TestX\n" + strings.Join(lines, "\n") + "\nPASS\nok  \texample\t0.1s\n"
}

func playwright(tests ...[3]string) string {
	specs := make([]string, 0, len(tests))
	for _, test := range tests {
		results := strings.Split(test[2], ",")
		rendered := make([]string, 0, len(results))
		for _, status := range results {
			rendered = append(rendered, fmt.Sprintf(`{"status": %q}`, status))
		}
		specs = append(specs, fmt.Sprintf(`{"title": %q, "tests": [{"status": %q, "results": [%s]}]}`, test[0], test[1], strings.Join(rendered, ",")))
	}
	return `{"suites": [{"title": "file.spec.ts", "specs": [], "suites": [{"title": "group", "specs": [` + strings.Join(specs, ",") + `]}]}]}`
}

func proven(t *testing.T, files map[string]string, results map[string]string) (string, string) {
	t.Helper()
	root := writeRepository(t, files)
	paths := make([]string, 0, len(results))
	for name, content := range results {
		path := root + "/" + name
		writeFiles(t, root, map[string]string{name: content})
		paths = append(paths, path)
	}
	problems, success := promises.CheckProven(root, paths)
	return strings.Join(problems, "\n"), success
}

func TestCheckProven_PassedTestsProveByWholeWord(t *testing.T) {
	text, success := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: TestLint (0.00s)",
		"    --- PASS: TestLint/lint-01_and_judge-01 (0.00s)",
		"    --- PASS: TestLint/lint-02 (0.00s)",
	)})

	assert.Empty(t, text)
	assert.Equal(t, "5 promises, 3 proven, 1 untested, 1 broken", success)
}

func TestCheckProven_AnIdInsideALongerWordProvesNothing(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: TestLint/lint-011 (0.00s)",
		"--- PASS: TestSomething_lint-01 (0.00s)",
		"--- PASS: TestLint/my-lint-02 (0.00s)",
		"--- PASS: TestLint/lint-01 (0.00s)",
	)})

	assert.Contains(t, text, "lint-02 is not proven")
	assert.Contains(t, text, "lint-011")
	assert.NotContains(t, text, "lint-01 is not proven")
}

func TestCheckProven_OnlyTheLastPartOfASubtestCounts(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: TestLint/lint-01/inner (0.00s)",
		"--- PASS: TestLint_lint-02/inner (0.00s)",
	)})

	assert.Contains(t, text, "lint-01 is not proven")
	assert.Contains(t, text, "lint-02 is not proven")
}

func TestCheckProven_TopLevelNamesCount(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: TestLint_lint-01_x (0.00s)",
		"--- PASS: Test_lint-02 (0.00s)",
		"--- PASS: Test_judge-01 (0.00s)",
	)})

	assert.Empty(t, text)
}

func TestCheckProven_FailedOrSkippedTestsProveNothingAndAreReportedWhenAnotherPasses(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: TestA/lint-01 (0.00s)",
		"--- FAIL: TestB/lint-01 (0.00s)",
		"--- SKIP: TestC/lint-01 (0.00s)",
		"--- FAIL: TestB/lint-02 (0.00s)",
		"--- PASS: TestD/judge-01 (0.00s)",
	)})

	assert.Contains(t, text, "TestB/lint-01 failed")
	assert.Contains(t, text, "TestC/lint-01 was skipped")
	assert.Contains(t, text, "lint-02 is not proven")
	assert.NotContains(t, text, "TestB/lint-02 failed")
}

func TestCheckProven_APromiseInBrokenOrUntestedMayBeFailedOrSkipped(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: T/lint-01 (0.00s)",
		"--- PASS: T/lint-02 (0.00s)",
		"--- PASS: T/judge-01 (0.00s)",
		"--- FAIL: T/lint-03 (0.00s)",
		"--- SKIP: T/judge-02 (0.00s)",
	)})

	assert.Empty(t, text)
}

func TestCheckProven_ProvenPromisesMustLeaveTheTwoFiles(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: T/lint-01 (0.00s)",
		"--- PASS: T/lint-02 (0.00s)",
		"--- PASS: T/lint-03 (0.00s)",
		"--- PASS: T/judge-01 (0.00s)",
		"--- PASS: T/judge-02 (0.00s)",
	)})

	assert.Contains(t, text, "lint-03 is in broken.yml but test T/lint-03 passed: take it out of that file, it is protected now")
	assert.Contains(t, text, "judge-02 is in untested.yml but test T/judge-02 passed: take it out of that file, it is protected now")
}

func TestCheckProven_UnknownIdOfAKnownFeature(t *testing.T) {
	text, _ := proven(t, cleanFiles(), map[string]string{"r.txt": goTest(
		"--- PASS: T/lint-01 (0.00s)",
		"--- PASS: T/lint-02 (0.00s)",
		"--- PASS: T/judge-01 (0.00s)",
		"--- PASS: T/lint-99 (0.00s)",
		"--- PASS: T/other-99 (0.00s)",
		"--- PASS: T/lint-9 (0.00s)",
	)})

	assert.Contains(t, text, "T/lint-99 names lint-99")
	assert.Contains(t, text, "the list does not have it")
	assert.NotContains(t, text, "other-99")
	assert.NotContains(t, text, "lint-9 ")
}

func TestCheckProven_FeaturesAreKnownByTheirIdsToo(t *testing.T) {
	files := with(cleanFiles(), map[string]string{
		"promises/list/baseline.yml": featureOf("base-01"),
	})
	text, _ := proven(t, files, map[string]string{"r.txt": goTest(
		"--- PASS: T/lint-01 (0.00s)",
		"--- PASS: T/lint-02 (0.00s)",
		"--- PASS: T/judge-01 (0.00s)",
		"--- PASS: T/base-01 (0.00s)",
		"--- PASS: T/base-02 (0.00s)",
	)})

	assert.Contains(t, text, "base-02")
}

func TestCheckProven_ResultsFilesMustHoldTests(t *testing.T) {
	root := writeRepository(t, cleanFiles())
	writeFiles(t, root, map[string]string{"empty.txt": "  \n", "none.txt": "ok  \texample\t0.1s\n", "bad.json": "{not json", "nothing.json": `{"suites": []}`})

	problems, _ := promises.CheckProven(root, []string{root + "/missing.txt", root + "/empty.txt", root + "/none.txt", root + "/bad.json", root + "/nothing.json"})
	text := strings.Join(problems, "\n")

	assert.Contains(t, text, "missing.txt cannot be read")
	assert.Contains(t, text, "empty.txt is empty")
	assert.Contains(t, text, "none.txt holds no test")
	assert.Contains(t, text, "bad.json is not a valid Playwright report")
	assert.Contains(t, text, "nothing.json holds no test")
}

func TestCheckProven_NoResultsFileIsAProblem(t *testing.T) {
	problems, _ := promises.CheckProven(writeRepository(t, cleanFiles()), nil)

	require.NotEmpty(t, problems)
	assert.Contains(t, problems[0], "no results file")
}

func TestCheckProven_PlaywrightReport(t *testing.T) {
	report := playwright(
		[3]string{"lint-01 passes", "expected", "passed"},
		[3]string{"lint-02 flaky", "flaky", "failed,passed"},
		[3]string{"judge-01 skipped", "skipped", "skipped"},
		[3]string{"judge-01 fails", "unexpected", "failed"},
	)

	text, success := proven(t, cleanFiles(), map[string]string{"r.json": report})

	assert.Contains(t, text, "judge-01 is not proven")
	assert.NotContains(t, text, "lint-02")
	assert.NotContains(t, text, "lint-01")
	assert.Empty(t, success)
}

func TestCheckProven_PlaywrightFailedAndSkippedNamesWhenAnotherPasses(t *testing.T) {
	report := playwright(
		[3]string{"lint-01 passes", "expected", "passed"},
		[3]string{"lint-01 again", "unexpected", "timedOut"},
		[3]string{"lint-01 off", "skipped", "skipped"},
		[3]string{"lint-02", "expected", "passed"},
		[3]string{"judge-01", "expected", "passed"},
	)

	text, _ := proven(t, cleanFiles(), map[string]string{"r.json": report})

	assert.Contains(t, text, "lint-01 again failed")
	assert.Contains(t, text, "lint-01 off was skipped")
}

func TestCheckProven_PlaywrightStatusWithoutResults(t *testing.T) {
	report := `{"suites": [{"specs": [
		{"title": "lint-01", "tests": [{"status": "flaky", "results": []}]},
		{"title": "lint-02", "tests": [{"status": "unexpected", "results": []}]},
		{"title": "judge-01", "tests": [{"status": "skipped"}]}
	]}]}`

	text, _ := proven(t, cleanFiles(), map[string]string{"r.json": report})

	assert.NotContains(t, text, "lint-01 is not")
	assert.Contains(t, text, "lint-02 is not proven")
	assert.Contains(t, text, "judge-01 is not proven")
}

func TestCheckProven_BothFormatsTogether(t *testing.T) {
	text, success := proven(t, cleanFiles(), map[string]string{
		"a.txt":  goTest("--- PASS: T/lint-01 (0.00s)", "--- PASS: T/lint-02 (0.00s)"),
		"b.json": playwright([3]string{"judge-01", "expected", "passed"}),
	})

	assert.Empty(t, text)
	assert.Equal(t, "5 promises, 3 proven, 1 untested, 1 broken", success)
}

func TestCheckProven_AMalformedListStopsTheCheck(t *testing.T) {
	root := writeRepository(t, with(cleanFiles(), map[string]string{"promises/list/lint.yml": "promises: ["}))
	writeFiles(t, root, map[string]string{"r.txt": goTest("--- PASS: T/lint-01 (0.00s)")})

	problems, success := promises.CheckProven(root, []string{root + "/r.txt"})

	assert.Empty(t, success)
	assert.Contains(t, strings.Join(problems, "\n"), "is not valid YAML")
}
