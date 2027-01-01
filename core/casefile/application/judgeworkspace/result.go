package judgeworkspace

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

const (
	JudgedByLocal  = "local"
	JudgedByServer = "server"
)

type ProjectResult struct {
	Name                      string
	Verdict                   string
	CommitSHA                 string
	Branch                    string
	StartedAt                 time.Time
	FindingsCount             int
	ViolationsCount           int
	CoveragePercent           float64
	CoverageSkipped           bool
	NewCodeCoveragePercent    float64
	NewCodeMeasured           bool
	CoverageByFile            []evidencedto.FileCoverage
	PreviousCoverageByFile    []evidencedto.FileCoverage
	BaselineHasCoverageByFile bool
	Rulings                   []finalize.RulingView
	Findings                  []evidencedto.Finding
	Violations                []evidencedto.Violation
	Delta                     Delta
	Newness                   Newness
	FirstRun                  bool
	JudgedBy                  string
	ServerURL                 string
	ComparedBranch            string
	ServerProjectKey          string
	GateFrom                  string
	PullRequestNotFiled       string
	TargetFile                string
	GateAdopted               bool
	BuildWarning              string
	CoverageNotes             []CoverageNote
	NoCoverageData            bool
	CoverageLostToFailedTests bool
	UnanalyzedTools           []string
	NotLookedAt               []finalize.NotLookedAt
	ReportedTools             []string
	ToolFailures              []evidencedto.ToolFailure
	ArchitectureCollected     bool
	NotJudged                 string
	UncommittedChanges        []string
	MissingBranch             MissingBranch
}

func (r ProjectResult) Judged() bool { return r.NotJudged == "" }

func (r ProjectResult) CoverageMeasured() bool {
	return r.Judged() && !r.CoverageSkipped && !r.NoCoverageData
}

func (r ProjectResult) MeasuredCoverage() *float64 {
	if !r.CoverageMeasured() {
		return nil
	}
	percent := r.CoveragePercent
	return &percent
}

func (r ProjectResult) WithoutQualityGate() bool {
	subtypes := make([]string, 0, len(r.Rulings))
	for _, ruling := range r.Rulings {
		subtypes = append(subtypes, ruling.Subtype)
	}
	basis, err := verdict.NewBasis(subtypes)
	return err == nil && !basis.IncludesGate()
}

func (r ProjectResult) AnalysisIncomplete() bool { return len(r.ToolFailures) > 0 }

func (r ProjectResult) NobodyLooked() bool { return len(r.ReportedTools) == 0 }

func (r ProjectResult) FindingStatus(fingerprint string) string {
	if !r.Delta.HasPreviousFindings {
		return ""
	}
	if r.Delta.NewFingerprints[fingerprint] {
		return storedverdicts.StatusNew
	}
	return storedverdicts.StatusExisting
}

func (r ProjectResult) ViolationStatus(violation evidencedto.Violation) string {
	if !r.Delta.HasArchPrevious {
		return ""
	}
	if r.Delta.NewViolationIDs[violation.ID()] {
		return storedverdicts.StatusNew
	}
	return storedverdicts.StatusExisting
}

func (r ProjectResult) Stored() storedverdicts.Verdict {
	stored := storedverdicts.Verdict{
		Name:               r.Name,
		Outcome:            r.Verdict,
		CommitSHA:          r.CommitSHA,
		Branch:             r.Branch,
		StartedAt:          r.StartedAt,
		Absolute:           r.Newness.Findings == AbsoluteRun,
		Compared:           r.Newness.Findings == Compared,
		AnalysisIncomplete: r.AnalysisIncomplete(),
		UncommittedChanges: r.UncommittedChanges,
	}
	for _, failed := range r.ToolFailures {
		stored.ToolFailures = append(stored.ToolFailures, storedverdicts.ToolFailure{Tool: failed.Tool, Reason: failed.Reason, Degraded: failed.Degraded})
	}
	for _, note := range r.Notes() {
		stored.Notes = append(stored.Notes, storedverdicts.Note{Code: string(note.Code()), Text: note.Text()})
	}
	if r.CoverageMeasured() {
		coverage := r.CoveragePercent
		stored.CoveragePercent = &coverage
	}
	for _, found := range r.Findings {
		stored.Findings = append(stored.Findings, storedverdicts.Finding{
			Tool:        found.Tool,
			RuleID:      found.RuleID,
			Severity:    found.Severity,
			FilePath:    found.FilePath,
			Line:        found.Line,
			Message:     found.Message,
			Fingerprint: found.FingerprintID,
			Status:      r.FindingStatus(found.FingerprintID),
			Provenance:  evidencedto.ProvenanceName(found.Provenance),
		})
	}
	for _, violation := range r.Violations {
		stored.Violations = append(stored.Violations, storedverdicts.Violation{
			Rule:      violation.Rule,
			SourcePkg: violation.SourcePkg,
			TargetPkg: violation.TargetPkg,
			Message:   violation.Message,
			Status:    r.ViolationStatus(violation),
		})
	}
	if r.Delta.HasPrevious || r.Delta.HasArchPrevious {
		stored.Delta = &storedverdicts.Delta{
			HasPrevious:     r.Delta.HasPreviousFindings,
			NewCount:        r.Delta.NewCount,
			FixedCount:      r.Delta.FixedCount,
			WhyFixedUnknown: r.Delta.WhyFixedUnknown,
			ExistingCount:   r.Delta.ExistingCount,
		}
	}
	return stored
}

type SkippedProject struct {
	Name   string
	Reason string
}

type Result struct {
	Projects  []ProjectResult
	Skipped   []SkippedProject
	StartedAt time.Time
}

func (r Result) Unapproved() bool {
	for _, project := range r.Projects {
		if !finalize.Approves(project.Verdict) {
			return true
		}
	}
	return false
}
