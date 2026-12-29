package contextmap_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/tools/contextmap"
)

const validMap = `contexts:
  organization:
    kind: generic
    does: Keeps the organizations.
    words:
      Tenant: An organization.
  project:
    kind: supporting
    does: Registers projects.
    words:
      Project: A part of a repository.
    shares: [organization]
  casefile:
    kind: core
    does: Judges runs.
    words:
      CaseFile: One run.
    shares: [organization, project]
    asks: [project]
reopen_when:
  casefile: Evidence arrives by another way.
`

func problemsOf(data string) []string {
	parsedMap, problems := contextmap.Parse([]byte(data))
	return append(problems, contextmap.Validate(parsedMap)...)
}

func TestParse_ReadsTheMapInTheOrderOfTheFile(t *testing.T) {
	parsedMap, problems := contextmap.Parse([]byte(validMap))

	require.Empty(t, problems)
	require.Len(t, parsedMap.Contexts, 3)
	assert.Equal(t, "organization", parsedMap.Contexts[0].Name)
	assert.Equal(t, "casefile", parsedMap.Contexts[2].Name)
	assert.Equal(t, "core", parsedMap.Contexts[2].Kind)
	assert.Equal(t, []string{"organization", "project"}, parsedMap.Contexts[2].Shares)
	assert.Equal(t, []string{"project"}, parsedMap.Contexts[2].Asks)
	assert.Equal(t, contextmap.Word{Name: "CaseFile", Meaning: "One run."}, parsedMap.Contexts[2].Words[0])
	assert.Equal(t, []contextmap.Reopen{{Name: "casefile", Text: "Evidence arrives by another way."}}, parsedMap.Reopen)
}

func TestValidate_ValidMapHasNoProblems(t *testing.T) {
	assert.Empty(t, problemsOf(validMap))
}

func TestChecks_NameWhatAndWhere(t *testing.T) {
	cases := map[string]struct {
		data string
		want []string
	}{
		"a misspelt key": {
			strings.Replace(validMap, "shares: [organization]", "shres: [organization]", 1),
			[]string{`.gavel/context-map.yml:`, `unknown key "shres" in context "project"`},
		},
		"the old readers key": {
			validMap + "readers:\n  search:\n    does: Finds.\n",
			[]string{`unknown key "readers"`},
		},
		"a key of the map twice": {
			strings.Replace(validMap, "    kind: supporting\n", "    kind: supporting\n    kind: core\n", 1),
			[]string{`key "kind" twice`},
		},
		"does missing": {
			strings.Replace(validMap, "    does: Registers projects.\n", "", 1),
			[]string{`context "project": does is missing`},
		},
		"kind missing": {
			strings.Replace(validMap, "    kind: supporting\n", "", 1),
			[]string{`context "project": kind is missing`},
		},
		"kind not known": {
			strings.Replace(validMap, "kind: supporting", "kind: shiny", 1),
			[]string{`context "project": kind "shiny" is not core, supporting or generic`},
		},
		"no words": {
			strings.Replace(validMap, "    words:\n      Project: A part of a repository.\n", "", 1),
			[]string{`context "project": has no words`},
		},
		"a word without meaning": {
			strings.Replace(validMap, "Project: A part of a repository.", `Project: ""`, 1),
			[]string{`context "project": word "Project" has no meaning`},
		},
		"shares an unknown context": {
			strings.Replace(validMap, "shares: [organization]", "shares: [ghost]", 1),
			[]string{`context "project": shares "ghost", which is not a context of the map`},
		},
		"asks an unknown context": {
			strings.Replace(validMap, "asks: [project]", "asks: [ghost]", 1),
			[]string{`context "casefile": asks "ghost", which is not a context of the map`},
		},
		"reopen_when names an unknown context": {
			strings.Replace(validMap, "  casefile: Evidence", "  ghost: Evidence", 1),
			[]string{`reopen_when: "ghost" is not a context of the map`},
		},
		"uses itself": {
			strings.Replace(validMap, "asks: [project]", "asks: [casefile]", 1),
			[]string{`context "casefile": asks itself`},
		},
		"a list with something twice": {
			strings.Replace(validMap, "shares: [organization, project]", "shares: [organization, organization]", 1),
			[]string{`context "casefile": shares lists "organization" twice`},
		},
		"a word in two contexts": {
			strings.Replace(validMap, "Project: A part", "Tenant: A part", 1),
			[]string{`word "Tenant" is in two contexts: organization and project`},
		},
		"not valid yaml": {
			"contexts: [",
			[]string{`is not valid YAML`},
		},
		"a map that is not a map": {
			"- a\n",
			[]string{`.gavel/context-map.yml:1: the map must be a mapping`},
		},
		"an empty file": {
			"",
			[]string{`is empty`},
		},
		"a list that is not text": {
			strings.Replace(validMap, "shares: [organization]", "shares: [[a]]", 1),
			[]string{`shares must be a list of names`},
		},
		"a context that is not a mapping": {
			"contexts:\n  a: text\n",
			[]string{`context "a" must be a mapping`},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := strings.Join(problemsOf(tc.data), "\n")
			for _, want := range tc.want {
				assert.Contains(t, got, want)
			}
		})
	}
}

func TestChecks_SayAllTheProblemsNotTheFirst(t *testing.T) {
	data := strings.Replace(validMap, "kind: supporting", "kind: shiny", 1)
	data = strings.Replace(data, "asks: [project]", "asks: [ghost]", 1)

	assert.Len(t, problemsOf(data), 2)
}

func context(name, uses string) string {
	return "  " + name + ":\n    kind: generic\n    does: Does.\n    words:\n      " + strings.ToUpper(name) + ": Means.\n" + uses
}

func TestValidate_CycleOfThree(t *testing.T) {
	data := "contexts:\n" +
		context("a", "    asks: [b]\n") +
		context("b", "    shares: [c]\n") +
		context("c", "    asks: [a]\n")

	assert.Equal(t, []string{"the relations make a cycle: a -> b -> c -> a"}, problemsOf(data))
}

func TestValidate_TwoContextsThatUseEachOtherAreACycle(t *testing.T) {
	data := "contexts:\n" +
		context("a", "    asks: [b]\n") +
		context("b", "    asks: [a]\n")

	assert.Equal(t, []string{"the relations make a cycle: a -> b -> a"}, problemsOf(data))
}
