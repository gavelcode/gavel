package sendtoserver

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
)

type Ruling struct {
	Subtype string
	Passed  bool
	Detail  string
	State   string

	FailedForWhatIsNew *bool
}

type Verdict struct {
	Outcome     string
	Rulings     []Ruling
	EvaluatedAt time.Time
}

type Counters struct {
	FindingsCount   int
	CoveragePercent *float64
	HasTracking     bool
	NewCount        int
	ExistingCount   int
	ResolvedCount   int
}

type Judgement struct {
	Verdict  Verdict
	Counters Counters
}

type Report = finalize.Reported

type GateRule struct {
	Subtype     string
	Strategy    string
	Thresholds  map[string]float64
	Forbidden   []string
	MinResolved *int
	MinDelta    *float64
}

type Gate struct {
	Rules   []GateRule
	Decided bool
}

type Pleading struct {
	Number       int
	Title        string
	Petitioner   string
	SourceBranch string
	TargetBranch string
}

type Command struct {
	project       string
	projectName   string
	commitSHA     string
	branch        string
	startedAt     time.Time
	evidences     []evidencedto.Evidence
	report        Report
	targetPattern string
	defaultBranch string
	gate          Gate
	absolute      bool
	workspace     string
	findings      []evidencedto.Finding
	pleading      *Pleading
	scope         *RunScope
}

type CommandOption func(*Command)

func WithProjectName(name string) CommandOption {
	return func(c *Command) { c.projectName = name }
}

func WithTargetPattern(pattern string) CommandOption {
	return func(c *Command) { c.targetPattern = pattern }
}

func WithScope(pattern string, excludes []string) CommandOption {
	return func(c *Command) { c.scope = &RunScope{Pattern: pattern, Excludes: append([]string(nil), excludes...)} }
}

func WithDefaultBranch(branch string) CommandOption {
	return func(c *Command) { c.defaultBranch = branch }
}

func WithGate(gate Gate) CommandOption {
	return func(c *Command) { c.gate = gate }
}

func WithAbsolute() CommandOption {
	return func(c *Command) { c.absolute = true }
}

func WithSourceFiles(workspace string, findings []evidencedto.Finding) CommandOption {
	return func(c *Command) {
		c.workspace = workspace
		c.findings = append([]evidencedto.Finding(nil), findings...)
	}
}

func WithPleading(pleading Pleading) CommandOption {
	return func(c *Command) { c.pleading = &pleading }
}

func NewCommand(project, commitSHA, branch string, startedAt time.Time, evidences []evidencedto.Evidence, report Report, opts ...CommandOption) (Command, error) {
	if strings.TrimSpace(project) == "" {
		return Command{}, fmt.Errorf("%w: project must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(commitSHA) == "" {
		return Command{}, fmt.Errorf("%w: commit_sha must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	if startedAt.IsZero() {
		return Command{}, fmt.Errorf("%w: started_at must not be zero", ErrInvalidCommand)
	}
	if strings.TrimSpace(report.Tests) == "" {
		return Command{}, fmt.Errorf("%w: tests must not be empty", ErrInvalidCommand)
	}
	cmd := Command{
		project:   project,
		commitSHA: commitSHA,
		branch:    branch,
		startedAt: startedAt,
		evidences: evidences,
		report:    report,
	}
	for _, opt := range opts {
		opt(&cmd)
	}
	if cmd.pleading != nil && cmd.pleading.Number <= 0 {
		return Command{}, fmt.Errorf("%w: pleading number must be greater than zero", ErrInvalidCommand)
	}
	return cmd, nil
}

func (c Command) Project() string { return c.project }

func (c Command) ProjectName() string {
	if strings.TrimSpace(c.projectName) == "" {
		return c.project
	}
	return c.projectName
}
func (c Command) CommitSHA() string                 { return c.commitSHA }
func (c Command) Branch() string                    { return c.branch }
func (c Command) StartedAt() time.Time              { return c.startedAt }
func (c Command) Evidences() []evidencedto.Evidence { return c.evidences }
func (c Command) Report() Report                    { return c.report }
func (c Command) TargetPattern() string             { return c.targetPattern }
func (c Command) DefaultBranch() string             { return c.defaultBranch }
func (c Command) Gate() Gate                        { return c.gate }
func (c Command) Absolute() bool                    { return c.absolute }
func (c Command) Workspace() string                 { return c.workspace }

func (c Command) Scope() *RunScope {
	if c.scope == nil {
		return nil
	}
	return &RunScope{Pattern: c.scope.Pattern, Excludes: append([]string(nil), c.scope.Excludes...)}
}

func (c Command) Findings() []evidencedto.Finding {
	return append([]evidencedto.Finding(nil), c.findings...)
}

func (c Command) Pleading() (Pleading, bool) {
	if c.pleading == nil {
		return Pleading{}, false
	}
	return *c.pleading, true
}
