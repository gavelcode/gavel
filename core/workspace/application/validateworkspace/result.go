package validateworkspace

type IssueKind string

const (
	MissingDeclaration  IssueKind = "missing declaration"
	Declaration         IssueKind = "declaration"
	Structure           IssueKind = "structure"
	ByHand              IssueKind = "by hand"
	Architecture        IssueKind = "architecture"
	MissingArchitecture IssueKind = "missing architecture"
	Baseline            IssueKind = "baseline"
)

type Issue struct {
	Kind IssueKind
	Text string
}

type Result struct {
	ConfigPath string
	Repair     string
	Issues     []Issue
	Libraries  []string
	Notes      []string
}
