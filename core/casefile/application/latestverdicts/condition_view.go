package latestverdicts

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"

func ConditionOf(condition verdict.Condition) Condition {
	return Condition{
		Name:         condition.Name(),
		Operator:     condition.Operator().String(),
		Measured:     condition.Measured(),
		MeasuredText: condition.MeasuredText(),
		Limit:        condition.Limit(),
		LimitText:    condition.LimitText(),
		Unit:         condition.Unit().String(),
		Passed:       condition.Passed(),
	}
}
