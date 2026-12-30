package promises_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/tools/promises"
)

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	result := promises.Run(t.Context(), args)
	return result.Code, result.Out, result.Err
}

func TestRun_ListPassesAndSaysHowMany(t *testing.T) {
	code, out, errs := run(t, "list", writeRepository(t, cleanFiles()))

	assert.Zero(t, code, errs)
	assert.Equal(t, "the list is well formed: 5 promises\n", out)
}

func TestRun_ListFailsWithEveryProblemAndTheCount(t *testing.T) {
	code, out, errs := run(t, "list", writeRepository(t, with(cleanFiles(), map[string]string{
		"promises/broken.yml":   namesOf("lint-77"),
		"promises/untested.yml": namesOf("lint-78"),
	})))

	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Contains(t, errs, "lint-77")
	assert.Contains(t, errs, "lint-78")
	assert.Contains(t, errs, "2 problems")
}

func TestRun_ListWithOneProblemSaysProblem(t *testing.T) {
	code, _, errs := run(t, "list", writeRepository(t, map[string]string{"x": "y"}))

	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "1 problem\n")
}

func TestRun_ProvenPrintsTheOneLine(t *testing.T) {
	root := writeRepository(t, cleanFiles())
	writeFiles(t, root, map[string]string{"r.txt": goTest(
		"--- PASS: T/lint-01 (0.00s)", "--- PASS: T/lint-02 (0.00s)", "--- PASS: T/judge-01 (0.00s)",
	)})

	code, out, errs := run(t, "proven", root, root+"/r.txt")

	assert.Zero(t, code, errs)
	assert.Equal(t, "5 promises, 3 proven, 1 untested, 1 broken\n", out)
}

func TestRun_ProvenFails(t *testing.T) {
	root := writeRepository(t, cleanFiles())
	writeFiles(t, root, map[string]string{"r.txt": goTest("--- PASS: T/lint-01 (0.00s)")})

	code, _, errs := run(t, "proven", root, root+"/r.txt")

	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "lint-02 is not proven")
}

func TestRun_KeptPrintsTheNotesAndSucceeds(t *testing.T) {
	root := newGitRepository(t)
	revision := commit(t, root, cleanFiles())
	writeFiles(t, root, map[string]string{"promises/list/lint.yml": featureOf("lint-01", "lint-02"), "promises/broken.yml": ""})

	code, out, errs := run(t, "kept", root, revision)

	assert.Zero(t, code, errs)
	assert.Contains(t, out, "the owner took out lint-03\n")
	assert.Contains(t, out, "no promise went back since "+revision)
}

func TestRun_KeptFails(t *testing.T) {
	root := newGitRepository(t)
	revision := commit(t, root, cleanFiles())
	writeFiles(t, root, map[string]string{"promises/untested.yml": namesOf("judge-02", "lint-01")})

	code, _, errs := run(t, "kept", root, revision)

	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "lint-01")
}

func TestRun_KeptWithoutTheFolderSaysSo(t *testing.T) {
	root := newGitRepository(t)
	revision := commit(t, root, map[string]string{"README.md": "x"})

	code, out, _ := run(t, "kept", root, revision)

	require.Zero(t, code)
	assert.Contains(t, out, "has no promises/ folder")
}

func TestRun_Usage(t *testing.T) {
	for _, args := range [][]string{{}, {"list"}, {"list", ".", "x"}, {"proven", "."}, {"kept", "."}, {"kept", ".", "a", "b"}, {"nope", "."}} {
		code, _, errs := run(t, args...)

		assert.Equal(t, 2, code, args)
		assert.Contains(t, errs, "usage: promises list <repository>")
	}
}
