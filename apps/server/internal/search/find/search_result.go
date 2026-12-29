package find

type Kind string

const (
	KindProject  Kind = "project"
	KindCaseFile Kind = "casefile"
	KindFinding  Kind = "finding"
)

type SearchResult struct {
	Type        Kind
	ID          string
	ProjectKey  string
	CaseFileID  string
	ProjectName string
	RuleID      string
	FilePath    string
	Line        int
	CommitSHA   string
	Branch      string
	Outcome     string
	Judged      bool
}
