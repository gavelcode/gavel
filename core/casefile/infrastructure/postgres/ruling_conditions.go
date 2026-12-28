package postgres

import (
	"encoding/json"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type conditionDTO struct {
	Name     string  `json:"name"`
	Operator string  `json:"operator"`
	Measured float64 `json:"measured"`
	Limit    float64 `json:"limit"`
	Unit     string  `json:"unit"`
}

func conditionsColumn(conditions []verdict.Condition) (*string, error) {
	if len(conditions) == 0 {
		return nil, nil
	}
	dtos := make([]conditionDTO, 0, len(conditions))
	for _, condition := range conditions {
		dtos = append(dtos, conditionDTO{
			Name:     condition.Name(),
			Operator: condition.Operator().String(),
			Measured: condition.Measured(),
			Limit:    condition.Limit(),
			Unit:     condition.Unit().String(),
		})
	}
	encoded, err := json.Marshal(dtos)
	if err != nil {
		return nil, fmt.Errorf("marshal ruling conditions: %w", err)
	}
	column := string(encoded)
	return &column, nil
}

func conditionsFrom(column *string) ([]verdict.Condition, error) {
	dtos, err := conditionDTOsFrom(column)
	if err != nil {
		return nil, err
	}
	conditions := make([]verdict.Condition, 0, len(dtos))
	for _, dto := range dtos {
		condition, err := verdict.ReconstituteCondition(dto.Name, dto.Operator, dto.Measured, dto.Limit, dto.Unit)
		if err != nil {
			return nil, fmt.Errorf("ruling condition %q: %w", dto.Name, err)
		}
		conditions = append(conditions, condition)
	}
	return conditions, nil
}

func conditionViewsFrom(column *string) ([]latestverdicts.Condition, error) {
	conditions, err := conditionsFrom(column)
	if err != nil {
		return nil, err
	}
	if len(conditions) == 0 {
		return nil, nil
	}
	views := make([]latestverdicts.Condition, 0, len(conditions))
	for _, condition := range conditions {
		views = append(views, latestverdicts.Condition{
			Name:         condition.Name(),
			Operator:     condition.Operator().String(),
			Measured:     condition.Measured(),
			MeasuredText: condition.MeasuredText(),
			Limit:        condition.Limit(),
			LimitText:    condition.LimitText(),
			Unit:         condition.Unit().String(),
			Passed:       condition.Passed(),
		})
	}
	return views, nil
}

func conditionDTOsFrom(column *string) ([]conditionDTO, error) {
	if column == nil {
		return nil, nil
	}
	var dtos []conditionDTO
	if err := json.Unmarshal([]byte(*column), &dtos); err != nil {
		return nil, fmt.Errorf("unmarshal ruling conditions: %w", err)
	}
	return dtos, nil
}
