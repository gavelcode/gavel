package promises_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/tools/promises"
)

func problemsOf(t *testing.T, changes map[string]string) string {
	t.Helper()
	root := writeRepository(t, with(cleanFiles(), changes))
	return strings.Join(promises.CheckList(root), "\n")
}

func TestCheckList_ACleanListHasNoProblems(t *testing.T) {
	assert.Empty(t, promises.CheckList(writeRepository(t, cleanFiles())))
}

func TestCheckList_NoListIsAProblem(t *testing.T) {
	problems := promises.CheckList(writeRepository(t, map[string]string{"README.md": "x"}))

	assert.Len(t, problems, 1)
	assert.Contains(t, problems[0], "promises/list")
	assert.Contains(t, problems[0], "no list")
}

func TestCheckList_AFolderWithoutYamlFilesIsNoList(t *testing.T) {
	problems := promises.CheckList(writeRepository(t, map[string]string{"promises/list/notes.txt": "x"}))

	assert.Len(t, problems, 1)
}

func TestCheckList_UnknownKey(t *testing.T) {
	broken := strings.Replace(featureOf("lint-01"), "weight: normal", "weight: normal\n    colour: red", 1)

	text := problemsOf(t, map[string]string{"promises/list/lint.yml": broken, "promises/broken.yml": "", "promises/untested.yml": ""})

	assert.Contains(t, text, "promises/list/lint.yml")
	assert.Contains(t, text, "colour")
}

func TestCheckList_UnknownKeyAtTheTop(t *testing.T) {
	text := problemsOf(t, map[string]string{"promises/list/lint.yml": "title: x\n" + featureOf("lint-01"), "promises/broken.yml": "", "promises/untested.yml": ""})

	assert.Contains(t, text, "title")
}

func TestCheckList_RepeatedIdInOneFileAndAcrossFiles(t *testing.T) {
	text := problemsOf(t, map[string]string{
		"promises/list/lint.yml":  featureOf("lint-01", "lint-01"),
		"promises/list/judge.yml": featureOf("judge-01", "judge-02"),
		"promises/broken.yml":     "",
		"promises/untested.yml":   "",
	})

	assert.Contains(t, text, "lint-01 is repeated")
}

func TestCheckList_IdMustStartWithTheNameOfItsFile(t *testing.T) {
	text := problemsOf(t, map[string]string{
		"promises/list/lint.yml": featureOf("judge-09", "lint-1", "lint-01x", "lint-100"),
		"promises/broken.yml":    "",
		"promises/untested.yml":  "",
	})

	assert.Contains(t, text, `"judge-09"`)
	assert.Contains(t, text, `"lint-1"`)
	assert.Contains(t, text, `"lint-01x"`)
	assert.NotContains(t, text, `"lint-100"`)
	assert.Contains(t, text, "rename it")
}

func TestCheckList_EmptySaysAndCheck(t *testing.T) {
	broken := strings.Replace(featureOf("lint-01"), `says: "it says"`, `says: "  "`, 1)
	broken = strings.Replace(broken, `check: "it checks"`, `check: ""`, 1)

	text := problemsOf(t, map[string]string{"promises/list/lint.yml": broken, "promises/broken.yml": "", "promises/untested.yml": ""})

	assert.Contains(t, text, "lint-01: says is empty")
	assert.Contains(t, text, "lint-01: check is empty")
}

func TestCheckList_UnknownWeight(t *testing.T) {
	for _, weight := range []string{"huge", `""`} {
		broken := strings.Replace(featureOf("lint-01"), "weight: normal", "weight: "+weight, 1)

		text := problemsOf(t, map[string]string{"promises/list/lint.yml": broken, "promises/broken.yml": "", "promises/untested.yml": ""})

		assert.Contains(t, text, "lint-01: weight")
		assert.Contains(t, text, "serious, normal or small")
	}
}

func TestCheckList_TheThreeWeightsAreKnown(t *testing.T) {
	for _, weight := range []string{"serious", "normal", "small"} {
		body := strings.Replace(featureOf("lint-01"), "weight: normal", "weight: "+weight, 1)

		assert.Empty(t, problemsOf(t, map[string]string{"promises/list/lint.yml": body, "promises/broken.yml": "", "promises/untested.yml": ""}))
	}
}

func TestCheckList_SecondDocument(t *testing.T) {
	text := problemsOf(t, map[string]string{"promises/list/lint.yml": featureOf("lint-01", "lint-02", "lint-03") + "---\n" + featureOf("lint-04")})

	assert.Contains(t, text, "second YAML document")
}

func TestCheckList_NotYamlAndEmptyFiles(t *testing.T) {
	text := problemsOf(t, map[string]string{"promises/list/lint.yml": "promises: [", "promises/list/judge.yml": ""})

	assert.Contains(t, text, "promises/list/lint.yml is not valid YAML")
	assert.Contains(t, text, "promises/list/judge.yml is empty")
}

func TestCheckList_AnUnreadableFile(t *testing.T) {
	text := problemsOf(t, map[string]string{"promises/list/dir.yml/inner": "x"})

	assert.Contains(t, text, "promises/list/dir.yml cannot be read")
}

func TestCheckList_BrokenAndUntestedMustPointAtTheList(t *testing.T) {
	text := problemsOf(t, map[string]string{
		"promises/broken.yml":   namesOf("lint-03", "lint-03", "lint-77"),
		"promises/untested.yml": namesOf("judge-02", "lint-03", "gone-01", "gone-01"),
	})

	assert.Contains(t, text, "promises/broken.yml: lint-03 is repeated")
	assert.Contains(t, text, "promises/broken.yml: lint-77 is not in the list")
	assert.Contains(t, text, "promises/untested.yml: gone-01 is repeated")
	assert.Contains(t, text, "promises/untested.yml: gone-01 is not in the list")
	assert.Contains(t, text, "lint-03 is in broken.yml and in untested.yml")
}

func TestCheckList_BrokenAndUntestedMayBeMissingButNotMalformed(t *testing.T) {
	root := writeRepository(t, map[string]string{"promises/list/lint.yml": featureOf("lint-01")})
	assert.Empty(t, promises.CheckList(root))

	text := problemsOf(t, map[string]string{"promises/broken.yml": "a: b", "promises/untested.yml": "- [x]"})
	assert.Contains(t, text, "promises/broken.yml")
	assert.Contains(t, text, "promises/untested.yml")
}

func TestCheckList_EveryProblemTogether(t *testing.T) {
	problems := promises.CheckList(writeRepository(t, with(cleanFiles(), map[string]string{
		"promises/list/lint.yml": featureOf("lint-01", "lint-01", "judge-5"),
		"promises/broken.yml":    namesOf("lint-77"),
	})))

	assert.GreaterOrEqual(t, len(problems), 3)
}
