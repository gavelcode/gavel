package verdict

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/percent"
)

type Operator struct {
	value string
}

var (
	OperatorAtMost  = Operator{value: "at_most"}
	OperatorAtLeast = Operator{value: "at_least"}
)

var validOperators = map[string]Operator{
	"at_most":  OperatorAtMost,
	"at_least": OperatorAtLeast,
}

func (o Operator) String() string { return o.value }

type Unit struct {
	value string
}

var (
	UnitCount   = Unit{value: "count"}
	UnitPercent = Unit{value: "percent"}
)

var validUnits = map[string]Unit{
	"count":   UnitCount,
	"percent": UnitPercent,
}

func (u Unit) String() string { return u.value }

const ConditionResolved = "resolved"

type Condition struct {
	name     string
	operator Operator
	measured float64
	limit    float64
	unit     Unit
}

func AtLeast(name string, measured, limit float64, unit Unit) Condition {
	return Condition{name: name, operator: OperatorAtLeast, measured: measured, limit: limit, unit: unit}
}

func AtMost(name string, measured, limit float64, unit Unit) Condition {
	return Condition{name: name, operator: OperatorAtMost, measured: measured, limit: limit, unit: unit}
}

func ReconstituteCondition(name, operator string, measured, limit float64, unit string) (Condition, error) {
	if strings.TrimSpace(name) == "" {
		return Condition{}, fmt.Errorf("%w: condition name must not be blank", ErrInvalidVerdict)
	}
	parsedOperator, ok := validOperators[operator]
	if !ok {
		return Condition{}, fmt.Errorf("%w: invalid condition operator %q", ErrInvalidVerdict, operator)
	}
	parsedUnit, ok := validUnits[unit]
	if !ok {
		return Condition{}, fmt.Errorf("%w: invalid condition unit %q", ErrInvalidVerdict, unit)
	}
	if math.IsNaN(measured) || math.IsInf(measured, 0) || math.IsNaN(limit) || math.IsInf(limit, 0) {
		return Condition{}, fmt.Errorf("%w: condition numbers must be finite", ErrInvalidVerdict)
	}
	return Condition{name: name, operator: parsedOperator, measured: measured, limit: limit, unit: parsedUnit}, nil
}

func (c Condition) Name() string       { return c.name }
func (c Condition) Operator() Operator { return c.operator }
func (c Condition) Measured() float64  { return c.measured }
func (c Condition) Limit() float64     { return c.limit }
func (c Condition) Unit() Unit         { return c.unit }

func (c Condition) MeasuredText() string {
	if c.unit == UnitPercent {
		return percent.Figure(c.measured).Text()
	}
	return countText(c.measured)
}

func (c Condition) LimitText() string {
	if c.unit == UnitPercent {
		return percent.Figure(c.limit).Exact()
	}
	return countText(c.limit)
}

func countText(value float64) string {
	return strconv.FormatFloat(value, 'f', 0, 64)
}

func (c Condition) Passed() bool {
	if c.operator == OperatorAtLeast {
		return c.measured >= c.limit
	}
	return c.measured <= c.limit
}
