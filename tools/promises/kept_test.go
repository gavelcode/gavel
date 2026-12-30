package promises_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/tools/promises"
)

func keptFrom(t *testing.T, before, after map[string]string) ([]string, string, string) {
	t.Helper()
	root := newGitRepository(t)
	revision := commit(t, root, before)
	writeFiles(t, root, after)
	problems, notes := promises.CheckKept(t.Context(), root, revision)
	return problems, strings.Join(notes, "\n"), revision
}

func TestCheckKept_NothingChanged(t *testing.T) {
	problems, notes, revision := keptFrom(t, cleanFiles(), nil)

	assert.Empty(t, problems)
	assert.Equal(t, "no promise went back since "+revision, notes)
}

func TestCheckKept_AProvenPromiseCannotGoBack(t *testing.T) {
	problems, _, _ := keptFrom(t, cleanFiles(), map[string]string{
		"promises/untested.yml": namesOf("judge-02", "lint-01"),
		"promises/broken.yml":   namesOf("lint-03", "judge-01"),
	})

	text := strings.Join(problems, "\n")
	assert.Contains(t, text, "lint-01 was kept and proven and is now in untested.yml")
	assert.Contains(t, text, "judge-01 was kept and proven and is now in broken.yml")
	assert.Contains(t, text, "does not go back")
}

func TestCheckKept_AnUntestedPromiseCannotBecomeBroken(t *testing.T) {
	problems, _, _ := keptFrom(t, cleanFiles(), map[string]string{
		"promises/untested.yml": "",
		"promises/broken.yml":   namesOf("lint-03", "judge-02"),
	})

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "judge-02 was in untested.yml and is now in broken.yml")
}

func TestCheckKept_ImprovementsAndNewIdsAreAllowed(t *testing.T) {
	problems, notes, revision := keptFrom(t, cleanFiles(), map[string]string{
		"promises/broken.yml":     "",
		"promises/untested.yml":   namesOf("judge-02", "lint-03", "lint-04", "judge-03"),
		"promises/list/lint.yml":  featureOf("lint-01", "lint-02", "lint-03", "lint-04"),
		"promises/list/judge.yml": featureOf("judge-01", "judge-02", "judge-03"),
	})

	assert.Empty(t, problems)
	assert.Equal(t, "no promise went back since "+revision, notes)
}

func TestCheckKept_NewIdsMayEnterBroken(t *testing.T) {
	problems, _, _ := keptFrom(t, cleanFiles(), map[string]string{
		"promises/broken.yml":    namesOf("lint-03", "lint-04"),
		"promises/list/lint.yml": featureOf("lint-01", "lint-02", "lint-03", "lint-04"),
	})

	assert.Empty(t, problems)
}

func TestCheckKept_AnIdTheOwnerTookOutIsNamedAndDoesNotFail(t *testing.T) {
	problems, notes, revision := keptFrom(t, cleanFiles(), map[string]string{
		"promises/list/lint.yml": featureOf("lint-01", "lint-02"),
		"promises/broken.yml":    "",
	})

	assert.Empty(t, problems)
	assert.Equal(t, "the owner took out lint-03\nno promise went back since "+revision, notes)
}

func TestCheckKept_ARemovedFileTakesItsIdsOut(t *testing.T) {
	root := newGitRepository(t)
	revision := commit(t, root, cleanFiles())
	writeFiles(t, root, map[string]string{"promises/broken.yml": "", "promises/untested.yml": ""})
	git(t, root, "rm", "-q", "-f", "promises/list/judge.yml")

	problems, notes := promises.CheckKept(t.Context(), root, revision)

	assert.Empty(t, problems)
	assert.Equal(t, "the owner took out judge-01\nthe owner took out judge-02\nno promise went back since "+revision, strings.Join(notes, "\n"))
}

func TestCheckKept_ARevisionWithoutThePromisesFolderPasses(t *testing.T) {
	root := newGitRepository(t)
	revision := commit(t, root, map[string]string{"README.md": "x"})
	writeFiles(t, root, cleanFiles())

	problems, notes := promises.CheckKept(t.Context(), root, revision)

	assert.Empty(t, problems)
	assert.Equal(t, []string{"revision " + revision + " has no promises/ folder: nothing to compare"}, notes)
}

func TestCheckKept_AnUnknownRevisionIsAProblem(t *testing.T) {
	root := newGitRepository(t)
	commit(t, root, cleanFiles())

	problems, _ := promises.CheckKept(t.Context(), root, "no-such-branch")

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], `git does not know the revision "no-such-branch"`)
}

func TestCheckKept_ARevisionThatLooksLikeAnOption(t *testing.T) {
	root := newGitRepository(t)
	commit(t, root, cleanFiles())

	problems, _ := promises.CheckKept(t.Context(), root, "--output=x")

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "git does not know the revision")
}

func TestCheckKept_NotARepository(t *testing.T) {
	problems, _ := promises.CheckKept(t.Context(), writeRepository(t, cleanFiles()), "HEAD")

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "git does not know the revision")
}

func TestCheckKept_AMalformedListNowIsReportedFirst(t *testing.T) {
	problems, _, _ := keptFrom(t, cleanFiles(), map[string]string{"promises/list/lint.yml": "promises: ["})

	assert.Contains(t, strings.Join(problems, "\n"), "is not valid YAML")
}

func TestCheckKept_ARevisionWithAMalformedListStillCompares(t *testing.T) {
	files := with(cleanFiles(), map[string]string{"promises/list/judge.yml": "promises: ["})
	problems, _, _ := keptFrom(t, files, map[string]string{
		"promises/list/judge.yml": featureOf("judge-01", "judge-02"),
		"promises/untested.yml":   namesOf("judge-02", "lint-01"),
	})

	assert.Contains(t, strings.Join(problems, "\n"), "lint-01 was kept and proven")
}

func TestCheckKept_AnOlderRevisionOfTheBranch(t *testing.T) {
	root := newGitRepository(t)
	first := commit(t, root, cleanFiles())
	commit(t, root, map[string]string{"promises/untested.yml": namesOf("judge-02", "lint-01")})

	problems, _ := promises.CheckKept(t.Context(), root, first)

	assert.Len(t, problems, 1)
}

func TestCheckKept_AChangedPromiseIsNamedWithItsFieldsAndDoesNotFail(t *testing.T) {
	changed := strings.Replace(featureOf("lint-01", "lint-02", "lint-03"), `says: "it says"`, `says: "it says more"`, 1)
	changed = strings.Replace(changed, "weight: normal", "weight: serious", 1)
	changed = strings.Replace(changed, `check: "it checks"`, `check: "it checks again"`, 1)
	changed = strings.Replace(changed, `source: "docs/x.md"`, `source: "docs/y.md"`, 2)

	problems, notes, revision := keptFrom(t, cleanFiles(), map[string]string{"promises/list/lint.yml": changed})

	assert.Empty(t, problems)
	assert.Equal(t, "the owner changed lint-01: says, check, weight\nno promise went back since "+revision, notes)
}
