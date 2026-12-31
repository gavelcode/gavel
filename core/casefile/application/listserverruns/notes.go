package listserverruns

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/namedlist"
)

const (
	shortSHALength  = 7
	namedRunsLimit  = 3
	namedRunsJoiner = ", "
)

func notesOf(runs []RunView) []string {
	var commits []string
	for _, run := range runs {
		if run.JudgedByGate {
			continue
		}
		commits = append(commits, shortCommit(run.CommitSHA))
	}
	named := namedlist.New(commits).Summary(namedRunsLimit, namedRunsJoiner)
	switch len(commits) {
	case 0:
		return nil
	case 1:
		return []string{fmt.Sprintf("No quality gate judged the run of %s: nothing was demanded of it.", named)}
	default:
		return []string{fmt.Sprintf("No quality gate judged the runs of %s: nothing was demanded of them.", named)}
	}
}

func shortCommit(sha string) string {
	if len(sha) > shortSHALength {
		return sha[:shortSHALength]
	}
	return sha
}
