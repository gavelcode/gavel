package judgeworkspace

import "github.com/usegavel/gavel/core/casefile/application/sendtoserver"

type Options struct {
	ProjectKey       string
	Quick            bool
	Absolute         bool
	NoBaselineUpdate bool
	PartOfTheProject bool
	PRNumber         int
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
}

func (opts Options) ServerJudges(connected bool) bool {
	return connected && !opts.NoBaselineUpdate && !opts.PartOfTheProject && !opts.Quick
}
