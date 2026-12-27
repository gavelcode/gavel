package gateinput

import (
	"fmt"

	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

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

var knownTypes = []string{
	StrategyTypeCountBySeverity, StrategyTypeZeroTolerance, StrategyTypeMinPercentage,
	StrategyTypeForbiddenList, StrategyTypeMaxViolations, StrategyTypeMinNewCodeCoverage,
}

func (input StrategyInput) refuseForeignPayloads() error {
	given := map[string]bool{
		StrategyTypeCountBySeverity:    input.CountBySeverity != nil,
		StrategyTypeMinPercentage:      input.MinPercentage != nil,
		StrategyTypeForbiddenList:      input.ForbiddenList != nil,
		StrategyTypeMaxViolations:      input.MaxViolations != nil,
		StrategyTypeMinNewCodeCoverage: input.MinNewCodeCoverage != nil,
	}
	for _, name := range knownTypes {
		if given[name] && name != input.Type {
			return fmt.Errorf("%s does not belong to the strategy %s", name, input.Type)
		}
	}
	return nil
}
