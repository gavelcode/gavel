package reportchecks

import (
	"slices"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

func ConclusionOf(verdicts []storedverdicts.Verdict, unreadable []string) string {
	if len(unreadable) > 0 {
		return ConclusionFailure
	}
	for _, each := range verdicts {
		if !finalize.Approves(each.Outcome) {
			return ConclusionFailure
		}
	}
	return ConclusionSuccess
}

func OfTheNewestRun(verdicts []storedverdicts.Verdict) []storedverdicts.Verdict {
	var newest time.Time
	commit := ""
	for position, each := range verdicts {
		if position == 0 || each.StartedAt.After(newest) {
			newest = each.StartedAt
			commit = each.CommitSHA
		}
	}
	kept := make([]storedverdicts.Verdict, 0, len(verdicts))
	for _, each := range verdicts {
		if each.CommitSHA == commit {
			kept = append(kept, each)
		}
	}
	return kept
}

func WithUncommittedChanges(verdicts []storedverdicts.Verdict) []storedverdicts.Verdict {
	var kept []storedverdicts.Verdict
	for _, each := range verdicts {
		if len(each.UncommittedChanges) > 0 {
			kept = append(kept, each)
		}
	}
	return kept
}

func uncommittedChangesOf(verdicts []storedverdicts.Verdict) UncommittedChangesError {
	refused := UncommittedChangesError{}
	for _, each := range verdicts {
		refused.Projects = append(refused.Projects, each.Name)
		for _, file := range each.UncommittedChanges {
			if !slices.Contains(refused.Files, file) {
				refused.Files = append(refused.Files, file)
			}
		}
	}
	return refused
}

func OfTheProject(verdicts []storedverdicts.Verdict, project string) []storedverdicts.Verdict {
	kept := make([]storedverdicts.Verdict, 0, len(verdicts))
	for _, each := range verdicts {
		if each.Name == project {
			kept = append(kept, each)
		}
	}
	return kept
}

func findingsOf(verdicts []storedverdicts.Verdict, newOnly bool) []Finding {
	var found []Finding
	for _, each := range verdicts {
		for _, reported := range each.Findings {
			if newOnly && reported.Status == storedverdicts.StatusExisting {
				continue
			}
			found = append(found, Finding{
				Path:       reported.FilePath,
				Line:       reported.Line,
				Tool:       reported.Tool,
				RuleID:     reported.RuleID,
				Severity:   reported.Severity,
				Message:    reported.Message,
				Provenance: reported.Provenance,
			})
		}
	}
	return found
}

func projectsOf(verdicts []storedverdicts.Verdict) []Project {
	projects := make([]Project, 0, len(verdicts))
	for _, each := range verdicts {
		project := Project{Name: each.Name, Passed: finalize.Approves(each.Outcome), Coverage: each.CoveragePercent, New: len(each.Findings), Absolute: each.Absolute, NotJudged: each.NotJudged(), AnalysisIncomplete: each.AnalysisIncomplete}
		for _, failed := range each.ToolFailures {
			project.Incomplete = append(project.Incomplete, ToolFailure(failed))
		}
		for _, note := range each.Notes {
			project.Notes = append(project.Notes, Note(note))
		}
		if each.Compared && each.Delta != nil {
			project.Compared = true
			project.New = each.Delta.NewCount
			project.Fixed = each.Delta.FixedCount
			project.WhyFixedUnknown = each.Delta.WhyFixedUnknown
		}
		projects = append(projects, project)
	}
	return projects
}

func violationsOf(verdicts []storedverdicts.Verdict) []Violation {
	var found []Violation
	for _, each := range verdicts {
		for _, stated := range each.Violations {
			if stated.Status == storedverdicts.StatusExisting {
				continue
			}
			found = append(found, Violation{Rule: stated.Rule, SourcePkg: stated.SourcePkg, TargetPkg: stated.TargetPkg, Message: stated.Message})
		}
	}
	return found
}
