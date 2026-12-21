package gatepolicy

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
