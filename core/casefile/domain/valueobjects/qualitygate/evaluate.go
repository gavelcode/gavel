package qualitygate

import (
	"fmt"

	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/comparison"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/dossier"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/namedlist"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

const maxNamedFailures = 3

func (g Gate) Evaluate(held dossier.Dossier, compared *comparison.Comparison, circumstance circumstances.Circumstances) []verdict.Ruling {
	rulings := g.evaluateRules(held, compared, circumstance)
	rulings = append(rulings, toolExecutionRuling(held))
	if circumstance.TestsWereLeftOut() {
		return append(rulings, verdict.NotEvaluated(evidence.SubtypeTests))
	}
	if result, known := circumstance.Tests(); known {
		rulings = append(rulings, testsRuling(result, circumstance.FailedTests()))
	}
	return rulings
}

func (g Gate) evaluateRules(held dossier.Dossier, compared *comparison.Comparison, circumstance circumstances.Circumstances) []verdict.Ruling {
	rulings := make([]verdict.Ruling, 0, len(g.rules)+2)

	for _, rule := range g.rules {
		if reason, unmeasured := unmeasuredReasonFor(circumstance, rule.Subtype()); unmeasured {
			rulings = append(rulings, verdict.NewRuling(rule.Subtype(), false, "coverage was not measured: "+string(reason)))
			continue
		}
		content, hasEvidence := held.Content(rule.Subtype())
		if !hasEvidence && circumstance.Excuses(rule.Subtype()) {
			rulings = append(rulings, verdict.NotEvaluated(rule.Subtype()))
			continue
		}
		if !hasEvidence {
			rulings = append(rulings, verdict.NewRuling(rule.Subtype(), false, "no "+rule.Subtype().String()+" evidence was submitted"))
			continue
		}
		if measuredNothing(content) {
			rulings = append(rulings, verdict.NewRuling(rule.Subtype(), false, "coverage was not measured: "+string(casefilevo.CoverageNoData)))
			continue
		}
		outcome := rule.Strategy().Evaluate(content)
		comparedPassed, comparedDetail, comparedConditions, notCompared := evaluateComparison(rule, compared)

		passed := outcome.Passed() && comparedPassed
		detail := combineDetails(outcome.Detail(), comparedDetail)

		ruling := verdict.NewRuling(rule.Subtype(), passed, detail, append(outcome.Conditions(), comparedConditions...)...)
		if notCompared != "" {
			ruling = ruling.LeftIncomplete(notCompared)
		}
		rulings = append(rulings, ruling)
	}

	return rulings
}

func measuredNothing(content evidence.Content) bool {
	held, isCoverage := content.(coverage.Content)
	return isCoverage && !held.Measured()
}

func unmeasuredReasonFor(circumstance circumstances.Circumstances, subtype evidence.Subtype) (casefilevo.CoverageGapReason, bool) {
	if reason, gap := circumstance.CoverageGap(); gap && subtype.NeedsTests() {
		return reason, true
	}
	if subtype == evidence.SubtypeNewCodeCoverage {
		return circumstance.NewCodeGap()
	}
	return "", false
}

func evaluateComparison(rule Rule, compared *comparison.Comparison) (bool, string, []verdict.Condition, string) {
	if compared == nil {
		return true, "", nil, ""
	}

	passed := true
	detail := ""
	var conditions []verdict.Condition
	notCompared := ""

	if minimum := rule.MinResolved(); minimum != nil && compared.JudgesResolution() {
		if !compared.ReferenceKnew(rule.Subtype()) {
			notCompared = "resolved count not compared: the baseline has no " + rule.Subtype().String()
		} else {
			resolved := compared.Resolved(rule.Subtype())
			condition := verdict.AtLeast(verdict.ConditionResolved, float64(resolved), float64(*minimum), verdict.UnitCount)
			conditions = append(conditions, condition)
			if !condition.Passed() {
				passed = false
				detail = fmt.Sprintf("resolved %d (min %d)", resolved, *minimum)
			}
		}
	}

	if minDelta := rule.MinDelta(); minDelta != nil {
		if actual, measured := compared.CoverageChange(); measured {
			condition := verdict.AtLeast("coverage change", actual, *minDelta, verdict.UnitPercent)
			conditions = append(conditions, condition)
			if !condition.Passed() {
				passed = false
				detail = combineDetails(detail, "coverage delta "+condition.MeasuredText()+" (min "+condition.LimitText()+")")
			}
		} else {
			notCompared = "coverage change not compared: " + compared.WhyCoverageChangeIsUnknown()
		}
	}

	return passed, detail, conditions, notCompared
}

func combineDetails(absolute, delta string) string {
	if absolute == "" && delta == "" {
		return ""
	}
	if absolute == "" {
		return delta
	}
	if delta == "" {
		return absolute
	}
	return absolute + "; " + delta
}

func toolExecutionRuling(held dossier.Dossier) verdict.Ruling {
	var hard, degraded []toolexecution.Failure
	for _, failed := range held.ToolFailures() {
		if failed.Degraded() {
			degraded = append(degraded, failed)
		} else {
			hard = append(hard, failed)
		}
	}
	if len(hard) > 0 {
		return verdict.NewRuling(evidence.SubtypeToolExecution, false, toolExecutionReasons(hard))
	}
	if len(degraded) > 0 {
		return verdict.Incomplete(evidence.SubtypeToolExecution, "incomplete analysis — "+toolExecutionReasons(degraded))
	}
	return verdict.NewRuling(evidence.SubtypeToolExecution, true, "")
}

func toolExecutionReasons(failures []toolexecution.Failure) string {
	reasons := make([]string, 0, len(failures))
	for _, failed := range failures {
		tool := failed.Tool()
		if failed.Provenance().IsBridge() {
			tool += " (bridge)"
		}
		reasons = append(reasons, fmt.Sprintf("%s: %s", tool, failed.Reason()))
	}
	return namedlist.New(reasons).Distinct().Summary(maxNamedFailures, "; ")
}

func testsRuling(result casefilevo.TestResult, failed []string) verdict.Ruling {
	switch result {
	case casefilevo.TestsFailed:
		detail := "tests failed"
		if len(failed) > 0 {
			detail += ": " + namedlist.New(failed).Distinct().Summary(maxNamedFailures, ", ")
		}
		return verdict.NewRuling(evidence.SubtypeTests, false, detail)
	case casefilevo.TestsIncomplete:
		return verdict.NewRuling(evidence.SubtypeTests, false, "tests could not be fully run")
	case casefilevo.TestsPassed:
	}
	return verdict.NewRuling(evidence.SubtypeTests, true, "")
}
