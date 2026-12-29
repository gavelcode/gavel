package qualitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type CountBySeverity struct {
	maxError   int
	maxWarning int
	maxNote    int
}

func NewCountBySeverity(maxError, maxWarning, maxNote int) (CountBySeverity, error) {
	if maxError < 0 || maxWarning < 0 || maxNote < 0 {
		return CountBySeverity{}, fmt.Errorf("%w: thresholds must be non-negative", ErrInvalidStrategy)
	}
	return CountBySeverity{
		maxError:   maxError,
		maxWarning: maxWarning,
		maxNote:    maxNote,
	}, nil
}

func (c CountBySeverity) Evaluate(content evidence.Content) Outcome {
	fc, ok := content.(finding.Content)
	if !ok {
		return foreignEvidence(content)
	}
	counts := countBySeverity(fc.Findings())
	return c.checkThresholds(counts)
}

func countBySeverity(findings []finding.Finding) map[finding.Severity]int {
	counts := make(map[finding.Severity]int)
	for _, f := range findings {
		counts[f.Severity()]++
	}
	return counts
}

func (c CountBySeverity) MaxError() int   { return c.maxError }
func (c CountBySeverity) MaxWarning() int { return c.maxWarning }
func (c CountBySeverity) MaxNote() int    { return c.maxNote }

func (c CountBySeverity) checkThresholds(counts map[finding.Severity]int) Outcome {
	errors, warnings, notes := counts[finding.SeverityError], counts[finding.SeverityWarning], counts[finding.SeverityNote]
	conditions := []verdict.Condition{
		verdict.AtMost("errors", float64(errors), float64(c.maxError), verdict.UnitCount),
		verdict.AtMost("warnings", float64(warnings), float64(c.maxWarning), verdict.UnitCount),
		verdict.AtMost("notes", float64(notes), float64(c.maxNote), verdict.UnitCount),
	}
	var over []string
	if errors > c.maxError {
		over = append(over, fmt.Sprintf("%s (max %d)", counted(errors, "error"), c.maxError))
	}
	if warnings > c.maxWarning {
		over = append(over, fmt.Sprintf("%s (max %d)", counted(warnings, "warning"), c.maxWarning))
	}
	if notes > c.maxNote {
		over = append(over, fmt.Sprintf("%s (max %d)", counted(notes, "note"), c.maxNote))
	}
	if len(over) > 0 {
		return NewOutcome(false, strings.Join(over, "; "), conditions...)
	}
	return NewOutcome(true, "", conditions...)
}

func counted(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
