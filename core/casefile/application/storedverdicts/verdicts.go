package storedverdicts

import (
	"context"
	"errors"
	"time"
)

const (
	StatusNew      = "new"
	StatusExisting = "existing"
)

var ErrNoResults = errors.New("no judge results found under .gavel/results")

type Finding struct {
	Tool        string
	RuleID      string
	Severity    string
	FilePath    string
	Line        int
	Message     string
	Fingerprint string
	Status      string
	Provenance  string
}

type Violation struct {
	Rule      string
	SourcePkg string
	TargetPkg string
	Message   string
	Status    string
}

type Delta struct {
	HasPrevious     bool
	NewCount        int
	FixedCount      int
	WhyFixedUnknown string
	ExistingCount   int
}

type ToolFailure struct {
	Tool     string
	Reason   string
	Degraded bool
}

type Note struct {
	Code string
	Text string
}

type Verdict struct {
	Name               string
	Outcome            string
	CommitSHA          string
	Branch             string
	StartedAt          time.Time
	CoveragePercent    *float64
	Findings           []Finding
	Violations         []Violation
	Delta              *Delta
	Absolute           bool
	Compared           bool
	ToolFailures       []ToolFailure
	AnalysisIncomplete bool
	Notes              []Note
	UncommittedChanges []string
}

const NoteNotJudged = "not_judged"

func (v Verdict) NotJudged() bool {
	for _, note := range v.Notes {
		if note.Code == NoteNotJudged {
			return true
		}
	}
	return false
}

type Unreadable struct {
	Project  string
	Location string
}

type Loaded struct {
	Verdicts   []Verdict
	Unreadable []Unreadable
}

type Unfinished struct {
	Project   string
	Full      bool
	StartedAt time.Time
}

func (u Unfinished) NotKnown() bool { return u.Project == "" }

type Verdicts interface {
	Forget(ctx context.Context, workspace string, projects []string) error
	Leave(ctx context.Context, workspace string, runs []Unfinished) error
	Finish(ctx context.Context, workspace string, runs []Unfinished) error
	Unfinished(ctx context.Context, workspace string) ([]Unfinished, error)
	Save(ctx context.Context, workspace string, verdicts []Verdict) error
	Load(ctx context.Context, workspace string) (Loaded, error)
}
