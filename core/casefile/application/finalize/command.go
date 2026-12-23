package finalize

import (
	"fmt"
	"strings"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

type PrecomputedVerdict struct {
	Outcome     string
	Rulings     []RulingInput
	EvaluatedAt time.Time
}

type RulingInput struct {
	Subtype string
	Passed  bool
	Detail  string
}

type Command struct {
	tenantID           string
	caseFileID         string
	fingerprints       []string
	archIDs            []string
	archDelta          evidencedto.ViolationsDelta
	quick              bool
	absolute           bool
	noBaselineUpdate   bool
	precomputedVerdict *PrecomputedVerdict
	fileCoverage       []standing.FileCoverage
	unmeasured         *casefilevo.CoverageGapReason
	unmeasuredNewCode  *casefilevo.CoverageGapReason
	testResult         *casefilevo.TestResult
}

func NewCommand(tenantID, caseFileID string, opts ...Option) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(caseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID}
	for _, opt := range opts {
		opt(&cmd)
	}
	if pv := cmd.precomputedVerdict; pv != nil {
		if strings.TrimSpace(pv.Outcome) == "" {
			return Command{}, fmt.Errorf("%w: precomputed verdict outcome must not be empty", ErrInvalidCommand)
		}
		if pv.EvaluatedAt.IsZero() {
			return Command{}, fmt.Errorf("%w: precomputed verdict evaluatedAt must not be zero", ErrInvalidCommand)
		}
	}
	return cmd, nil
}

type Option func(*Command)

func WithFingerprints(fps []string) Option {
	return func(c *Command) { c.fingerprints = fps }
}

func WithArchIDs(ids []string) Option {
	return func(c *Command) { c.archIDs = ids }
}

func WithArchDelta(d evidencedto.ViolationsDelta) Option {
	return func(c *Command) { c.archDelta = d }
}

func WithQuick(q bool) Option {
	return func(c *Command) { c.quick = q }
}

func WithAbsolute(a bool) Option {
	return func(c *Command) { c.absolute = a }
}

func WithoutBaselineUpdate(skip bool) Option {
	return func(c *Command) { c.noBaselineUpdate = skip }
}

func WithFileCoverage(fc []standing.FileCoverage) Option {
	return func(c *Command) { c.fileCoverage = fc }
}

func WithUnmeasuredCoverage(reason casefilevo.CoverageGapReason) Option {
	return func(c *Command) { c.unmeasured = &reason }
}

func WithUnmeasuredNewCode(reason casefilevo.CoverageGapReason) Option {
	return func(c *Command) { c.unmeasuredNewCode = &reason }
}

func WithTestResult(result casefilevo.TestResult) Option {
	return func(c *Command) { c.testResult = &result }
}

func WithPrecomputedVerdict(v PrecomputedVerdict) Option {
	return func(c *Command) { c.precomputedVerdict = &v }
}

func (c Command) TenantID() string                                  { return c.tenantID }
func (c Command) CaseFileID() string                                { return c.caseFileID }
func (c Command) Fingerprints() []string                            { return c.fingerprints }
func (c Command) ArchIDs() []string                                 { return c.archIDs }
func (c Command) ArchDelta() evidencedto.ViolationsDelta            { return c.archDelta }
func (c Command) Quick() bool                                       { return c.quick }
func (c Command) Absolute() bool                                    { return c.absolute }
func (c Command) NoBaselineUpdate() bool                            { return c.noBaselineUpdate }
func (c Command) FileCoverage() []standing.FileCoverage             { return c.fileCoverage }
func (c Command) UnmeasuredCoverage() *casefilevo.CoverageGapReason { return c.unmeasured }
func (c Command) UnmeasuredNewCode() *casefilevo.CoverageGapReason  { return c.unmeasuredNewCode }
func (c Command) TestResult() *casefilevo.TestResult                { return c.testResult }
func (c Command) PrecomputedVerdict() *PrecomputedVerdict           { return c.precomputedVerdict }
