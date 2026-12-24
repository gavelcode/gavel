package gateinput

import "github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"

const (
	StrategyTypeCountBySeverity    = gatepolicy.StrategyCountBySeverity
	StrategyTypeZeroTolerance      = gatepolicy.StrategyZeroTolerance
	StrategyTypeMinPercentage      = gatepolicy.StrategyMinPercentage
	StrategyTypeForbiddenList      = gatepolicy.StrategyForbiddenList
	StrategyTypeMaxViolations      = gatepolicy.StrategyMaxViolations
	StrategyTypeMinNewCodeCoverage = gatepolicy.StrategyMinNewCodeCoverage
)

type StrategyInput struct {
	Type               string
	CountBySeverity    *CountBySeverity
	MinPercentage      *MinPercentage
	ForbiddenList      *ForbiddenList
	MaxViolations      *MaxViolations
	MinNewCodeCoverage *MinNewCodeCoverage
}
