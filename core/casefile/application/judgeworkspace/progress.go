package judgeworkspace

type Step string

const (
	StepCollectingEvidence Step = "collecting evidence"
	StepEvaluatingGate     Step = "evaluating quality gate"
)

type PreparedBaseline struct {
	Project        string
	Source         string
	HasPrevious    bool
	Fingerprints   int
	ArchViolations int
}

type Progress interface {
	StructureIssue(issue string) error
	BaselinesPrepared(baselines []PreparedBaseline) error
	Started() error
	ProjectStarted(name string, position, total int) error
	Working(step Step) (finished func())
	Warn(message string) error
	Judged(result Result) error
}
