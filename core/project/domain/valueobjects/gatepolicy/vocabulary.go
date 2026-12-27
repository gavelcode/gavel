package gatepolicy

import "slices"

const (
	StrategyZeroTolerance      = "zero_tolerance"
	StrategyCountBySeverity    = "count_by_severity"
	StrategyMinPercentage      = "min_percentage"
	StrategyForbiddenList      = "forbidden_list"
	StrategyMaxViolations      = "max_violations"
	StrategyMinNewCodeCoverage = "min_new_code_coverage"
)

const (
	ThresholdMaxError   = "maxError"
	ThresholdMaxWarning = "maxWarning"
	ThresholdMaxNote    = "maxNote"
	ThresholdMin        = "min"
	ThresholdMax        = "max"
)

const (
	ConditionMinResolved = "min_resolved"
	ConditionMinDelta    = "min_delta"
)

var subjects = []string{
	"code_quality", "complexity", "sast", "secrets", "malware", "dast", "sca",
	"license", "coverage", "new_code_coverage", "architecture", "tool_execution", "tests",
}

var strategies = []string{
	StrategyZeroTolerance, StrategyCountBySeverity, StrategyMinPercentage,
	StrategyForbiddenList, StrategyMaxViolations, StrategyMinNewCodeCoverage,
}

type Vocabulary struct{}

func (Vocabulary) Strategies() []string { return slices.Clone(strategies) }

var findingSubjects = []string{"code_quality", "complexity", "sast", "secrets", "malware", "dast", "sca"}

var strategySubjects = map[string]string{
	StrategyMinPercentage:      "coverage",
	StrategyForbiddenList:      "license",
	StrategyMaxViolations:      "architecture",
	StrategyMinNewCodeCoverage: "new_code_coverage",
}

var strategyThresholds = map[string][]string{
	StrategyCountBySeverity:    {ThresholdMaxError, ThresholdMaxWarning, ThresholdMaxNote},
	StrategyMinPercentage:      {ThresholdMin},
	StrategyMaxViolations:      {ThresholdMax},
	StrategyMinNewCodeCoverage: {ThresholdMin},
}

var conditionSubjects = map[string][]string{
	ConditionMinResolved: append(slices.Clone(findingSubjects), "architecture"),
	ConditionMinDelta:    {"coverage"},
}

func compatible(subject, strategy string) bool {
	switch strategy {
	case StrategyZeroTolerance, StrategyCountBySeverity:
		return slices.Contains(findingSubjects, subject)
	default:
		return strategySubjects[strategy] == subject
	}
}
