package promises

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var idLike = regexp.MustCompile(`^(.+)` + idDigits)

type evidence struct {
	passed  []string
	failed  []string
	skipped []string
}

func wordsOf(name string) []string {
	last := name[strings.LastIndex(name, "/")+1:]
	words := strings.FieldsFunc(last, func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char) && char != '-'
	})
	out := make([]string, 0, len(words))
	for _, word := range words {
		if trimmed := strings.Trim(word, "-"); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (loaded state) prefixes() map[string]bool {
	known := map[string]bool{}
	for _, feature := range loaded.features {
		known[feature.Name] = true
	}
	for _, identifier := range loaded.order {
		if match := idLike.FindStringSubmatch(identifier); match != nil {
			known[match[1]] = true
		}
	}
	return known
}

func (found *evidence) add(name string, result outcome) {
	switch result {
	case passed:
		found.passed = append(found.passed, name)
	case failed:
		found.failed = append(found.failed, name)
	case skipped:
		found.skipped = append(found.skipped, name)
	}
}

func gather(loaded state, tests []test) (map[string]*evidence, []string) {
	named := map[string]*evidence{}
	known := loaded.prefixes()
	var problems []string
	for _, each := range tests {
		for _, word := range slices.Compact(slices.Sorted(slices.Values(wordsOf(each.name)))) {
			if loaded.has(word) {
				if named[word] == nil {
					named[word] = &evidence{}
				}
				named[word].add(each.name, each.outcome)
			} else if match := idLike.FindStringSubmatch(word); match != nil && known[match[1]] {
				problems = append(problems, fmt.Sprintf("test %s names %s and the list does not have it: fix the name or ask the owner to add the promise", each.name, word))
			}
		}
	}
	return named, slices.Compact(problems)
}

func (found *evidence) disagreements(identifier string) []string {
	problems := make([]string, 0, len(found.failed)+len(found.skipped))
	for _, name := range found.failed {
		problems = append(problems, fmt.Sprintf("test %s failed and names %s, which test %s passes: make it pass or take the id out of its name", name, identifier, found.passed[0]))
	}
	for _, name := range found.skipped {
		problems = append(problems, fmt.Sprintf("test %s was skipped and names %s, which test %s passes: run it or take the id out of its name", name, identifier, found.passed[0]))
	}
	return problems
}

func judge(loaded state, named map[string]*evidence) ([]string, int) {
	var problems []string
	proven := 0
	for _, identifier := range loaded.order {
		found := named[identifier]
		if found == nil {
			found = &evidence{}
		}
		inBroken := slices.Contains(loaded.broken, identifier)
		inUntested := slices.Contains(loaded.untested, identifier)
		switch {
		case len(found.passed) > 0:
			proven++
			problems = append(problems, protectedProblems(identifier, found, inBroken, inUntested)...)
			problems = append(problems, found.disagreements(identifier)...)
		case !inBroken && !inUntested:
			problems = append(problems, fmt.Sprintf("%s is not proven: no passed test names it; add a test that names it, or put it in untested.yml (kept) or broken.yml (not kept)", identifier))
		}
	}
	return problems, proven
}

func protectedProblems(identifier string, found *evidence, inBroken, inUntested bool) []string {
	var problems []string
	if inBroken {
		problems = append(problems, fmt.Sprintf("%s is in broken.yml but test %s passed: take it out of that file, it is protected now", identifier, found.passed[0]))
	}
	if inUntested {
		problems = append(problems, fmt.Sprintf("%s is in untested.yml but test %s passed: take it out of that file, it is protected now", identifier, found.passed[0]))
	}
	return problems
}

func CheckProven(repository string, results []string) ([]string, string) {
	loaded, listProblems := checkList(repository)
	if loaded.unreadable {
		return listProblems, ""
	}
	if len(results) == 0 {
		return []string{"no results file given: pass the output of go test -v or the Playwright json report"}, ""
	}
	var tests []test
	var problems []string
	for _, file := range results {
		read, fileProblems := readResults(file)
		tests = append(tests, read...)
		problems = append(problems, fileProblems...)
	}
	named, unknown := gather(loaded, tests)
	judged, proven := judge(loaded, named)
	problems = append(problems, unknown...)
	problems = append(problems, judged...)
	if len(problems) > 0 {
		return problems, ""
	}
	return nil, fmt.Sprintf("%d promises, %d proven, %d untested, %d broken", len(loaded.order), proven, len(loaded.untested), len(loaded.broken))
}
