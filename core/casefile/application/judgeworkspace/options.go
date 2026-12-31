package judgeworkspace

import "github.com/usegavel/gavel/core/casefile/application/sendtoserver"

type runOptions struct {
	ProjectKey       string
	Quick            bool
	Absolute         bool
	NoBaselineUpdate bool
	PartOfTheProject bool
	PRNumber         int
	ComparedBranch   string
	PRTitle          string
	PRAuthor         string
	PRBranch         string
	PRTarget         string
	TargetPattern    string
	ExcludePatterns  []string
	Workspace        string
	ServerURL        string
	DefaultBranch    string
	Gate             sendtoserver.Gate

	UncommittedChanges []string
}

func (opts runOptions) ServerJudges(connected bool) bool {
	return connected && !opts.NoBaselineUpdate && !opts.PartOfTheProject && !opts.Quick && len(opts.UncommittedChanges) == 0
}
