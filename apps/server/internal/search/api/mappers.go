package api

import (
	"strconv"

	"github.com/usegavel/gavel/apps/server/internal/search/find"
	"github.com/usegavel/gavel/core/platform/userinterface/api/gen"
)

const (
	shortCommitLength = 7
	pendingOutcome    = "pending"
)

func resultFromQuery(result find.SearchResult) gen.SearchResult {
	title, subtitle := textOf(result)
	var caseFileID *string
	if result.CaseFileID != "" {
		caseFileID = &result.CaseFileID
	}
	return gen.SearchResult{
		Type:       gen.SearchResultType(result.Type),
		Id:         result.ID,
		Title:      title,
		Subtitle:   subtitle,
		ProjectKey: result.ProjectKey,
		CaseFileId: caseFileID,
	}
}

func textOf(result find.SearchResult) (title, subtitle string) {
	switch result.Type {
	case find.KindProject:
		return result.ProjectName, result.ProjectKey
	case find.KindCaseFile:
		outcome := pendingOutcome
		if result.Judged {
			outcome = result.Outcome
		}
		return shortCommit(result.CommitSHA), result.Branch + " · " + outcome
	case find.KindFinding:
		return result.RuleID, placeOf(result.FilePath, result.Line)
	}
	return "", ""
}

func placeOf(path string, line int) string {
	if line == 0 {
		return path
	}
	return path + ":" + strconv.Itoa(line)
}

func shortCommit(commitSHA string) string {
	if len(commitSHA) <= shortCommitLength {
		return commitSHA
	}
	return commitSHA[:shortCommitLength]
}
