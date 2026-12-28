package judgeworkspace

import "context"

type Step string

const (
	StepCollectingEvidence Step = "collecting evidence"
	StepEvaluatingGate     Step = "evaluating quality gate"
)

type PreparedBaseline struct {
	Project             string
	Source              string
	HasPrevious         bool
	Fingerprints        int
	FingerprintsKnown   bool
	ArchViolations      int
	ArchViolationsKnown bool
}

type DefaultBranchDifference struct {
	ProjectKey string
	Server     string
	Declared   string
}

type Notices interface {
	PullRequestWithoutServer(ctx context.Context)
	PullRequestWithoutBranch(ctx context.Context, project string, number int)
	DefaultBranchDiffers(ctx context.Context, project string, difference DefaultBranchDifference)
}

type Progress interface {
	Notices
	StructureIssue(issue string) error
	BaselinesPrepared(baselines []PreparedBaseline) error
	Started() error
	ProjectStarted(name string, position, total int) error
	Working(step Step) (finished func())
	CheckoutWithoutBranch() error
	Judged(result Result) error
}
