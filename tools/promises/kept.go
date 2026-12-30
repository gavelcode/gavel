package promises

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

func resolveCommit(run gitRunner, revision string) (string, error) {
	out, err := run("rev-parse", "--verify", "--quiet", "--end-of-options", revision+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("git does not know the revision %q: use a branch, a tag or a commit that exists", revision)
	}
	return strings.TrimSpace(out), nil
}

func changedFields(before, now Promise) []string {
	var fields []string
	if before.Says != now.Says {
		fields = append(fields, "says")
	}
	if before.Check != now.Check {
		fields = append(fields, "check")
	}
	if before.Weight != now.Weight {
		fields = append(fields, "weight")
	}
	return fields
}

func regressions(before, now state) ([]string, []string) {
	var problems, notes []string
	for _, identifier := range before.order {
		wasBroken := slices.Contains(before.broken, identifier)
		wasUntested := slices.Contains(before.untested, identifier)
		isBroken := slices.Contains(now.broken, identifier)
		isUntested := slices.Contains(now.untested, identifier)
		if fields := changedFields(before.promises[identifier], now.promises[identifier]); now.has(identifier) && len(fields) > 0 {
			notes = append(notes, fmt.Sprintf("the owner changed %s: %s", identifier, strings.Join(fields, ", ")))
		}
		switch {
		case !now.has(identifier):
			notes = append(notes, "the owner took out "+identifier)
		case !wasBroken && !wasUntested && (isBroken || isUntested):
			file := "untested.yml"
			if isBroken {
				file = "broken.yml"
			}
			problems = append(problems, fmt.Sprintf("%s was kept and proven and is now in %s: a promise does not go back, take it out of that file and put its test back", identifier, file))
		case wasUntested && isBroken:
			problems = append(problems, fmt.Sprintf("%s was in untested.yml and is now in broken.yml: a promise that was kept does not go back, take it out of broken.yml", identifier))
		}
	}
	return problems, notes
}

func CheckKept(ctx context.Context, repository, revision string) ([]string, []string) {
	run := newGitRunner(ctx, repository)
	hash, err := resolveCommit(run, revision)
	if err != nil {
		return []string{err.Error()}, nil
	}
	past := revisionFiles{git: run, revision: hash}
	folder, err := past.listing(PromisesDir, false)
	if err != nil {
		return []string{fmt.Sprintf("cannot read revision %s: %v", revision, err)}, nil
	}
	if len(folder) == 0 {
		return nil, []string{fmt.Sprintf("revision %s has no promises/ folder: nothing to compare", revision)}
	}
	now, nowProblems := checkList(repository)
	if now.unreadable {
		return nowProblems, nil
	}
	before, _ := load(past)
	problems, notes := regressions(before, now)
	if len(problems) == 0 {
		notes = append(notes, "no promise went back since "+revision)
	}
	return problems, notes
}
