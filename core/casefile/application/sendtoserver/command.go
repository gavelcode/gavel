package sendtoserver

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

type RawEvidence struct {
	Format     string
	Source     string
	Data       []byte
	Provenance string
}

type Evidence struct {
	SARIF        []RawEvidence
	LCOV         []byte
	Architecture *evidencedto.Evidence
}

type Ruling struct {
	Subtype string
	Passed  bool
	Detail  string
}

type Verdict struct {
	Outcome     string
	Rulings     []Ruling
	EvaluatedAt time.Time
}

type Counters struct {
	FindingsCount   int
	CoveragePercent float64
	HasTracking     bool
	NewCount        int
	ExistingCount   int
	ResolvedCount   int
}

type Pleading struct {
	Number       int
	Title        string
	Petitioner   string
	SourceBranch string
}

type Command struct {
	project              string
	commitSHA            string
	branch               string
	evidence             Evidence
	verdict              Verdict
	counters             Counters
	targetPattern        string
	workspace            string
	findings             []evidencedto.Finding
	pleading             *Pleading
	pleadingAfterFailure bool
}

type CommandOption func(*Command)

func WithTargetPattern(pattern string) CommandOption {
	return func(c *Command) { c.targetPattern = pattern }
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

func WithPleadingAfterFailure() CommandOption {
	return func(c *Command) { c.pleadingAfterFailure = true }
}

func NewCommand(project, commitSHA, branch string, evidence Evidence, verdict Verdict, counters Counters, opts ...CommandOption) (Command, error) {
	if strings.TrimSpace(project) == "" {
		return Command{}, fmt.Errorf("%w: project must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(commitSHA) == "" {
		return Command{}, fmt.Errorf("%w: commitSHA must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(branch) == "" {
		return Command{}, fmt.Errorf("%w: branch must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(verdict.Outcome) == "" {
		return Command{}, fmt.Errorf("%w: verdict outcome must not be empty", ErrInvalidCommand)
	}
	cmd := Command{
		project:   project,
		commitSHA: commitSHA,
		branch:    branch,
		evidence:  evidence,
		verdict:   verdict,
		counters:  counters,
	}
	for _, opt := range opts {
		opt(&cmd)
	}
	if cmd.pleading != nil && cmd.pleading.Number <= 0 {
		return Command{}, fmt.Errorf("%w: pleading number must be greater than zero", ErrInvalidCommand)
	}
	return cmd, nil
}

func (c Command) Project() string            { return c.project }
func (c Command) CommitSHA() string          { return c.commitSHA }
func (c Command) Branch() string             { return c.branch }
func (c Command) Evidence() Evidence         { return c.evidence }
func (c Command) Verdict() Verdict           { return c.verdict }
func (c Command) Counters() Counters         { return c.counters }
func (c Command) TargetPattern() string      { return c.targetPattern }
func (c Command) Workspace() string          { return c.workspace }
func (c Command) PleadingAfterFailure() bool { return c.pleadingAfterFailure }

func (c Command) Findings() []evidencedto.Finding {
	return append([]evidencedto.Finding(nil), c.findings...)
}

func (c Command) Pleading() (Pleading, bool) {
	if c.pleading == nil {
		return Pleading{}, false
	}
	return *c.pleading, true
}
