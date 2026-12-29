package reportchecks

import "context"

const (
	ConclusionSuccess = "success"
	ConclusionFailure = "failure"
)

type ToolFailure struct {
	Tool     string
	Reason   string
	Degraded bool
}

type Note struct {
	Code string
	Text string
}

type Project struct {
	Name               string
	Passed             bool
	New                int
	Fixed              int
	WhyFixedUnknown    string
	Compared           bool
	Absolute           bool
	NotJudged          bool
	Coverage           *float64
	Incomplete         []ToolFailure
	AnalysisIncomplete bool
	Notes              []Note
}

type Violation struct {
	Rule      string
	SourcePkg string
	TargetPkg string
	Message   string
}

type Finding struct {
	Path       string
	Line       int
	Tool       string
	RuleID     string
	Severity   string
	Message    string
	Provenance string
}

func (r Report) HasDefaultName() bool { return r.Name == "" || r.Name == DefaultCheckName }

type Report struct {
	Name       string
	HeadSHA    string
	Conclusion string
	Projects   []Project
	Violations []Violation
	Findings   []Finding
	Unreadable []string
}

type Published struct {
	CheckRunID int64
	URL        string
}

type Publisher interface {
	Publish(ctx context.Context, report Report) (Published, error)
	UpsertComment(ctx context.Context, prNumber int, report Report) error
}

type Progress interface {
	Skipped(location string) error
}
