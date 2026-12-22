package getpolicy

import "github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"

const (
	StrategyZeroTolerance      = gatepolicy.StrategyZeroTolerance
	StrategyCountBySeverity    = gatepolicy.StrategyCountBySeverity
	StrategyMinPercentage      = gatepolicy.StrategyMinPercentage
	StrategyForbiddenList      = gatepolicy.StrategyForbiddenList
	StrategyMaxViolations      = gatepolicy.StrategyMaxViolations
	StrategyMinNewCodeCoverage = gatepolicy.StrategyMinNewCodeCoverage
)

const (
	ThresholdMaxError   = gatepolicy.ThresholdMaxError
	ThresholdMaxWarning = gatepolicy.ThresholdMaxWarning
	ThresholdMaxNote    = gatepolicy.ThresholdMaxNote
	ThresholdMin        = gatepolicy.ThresholdMin
	ThresholdMax        = gatepolicy.ThresholdMax
)
