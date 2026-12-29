package projectregistry

import (
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/project/application/create"
	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaredproject"
)

const (
	sectionName          = "name"
	sectionPattern       = "pattern"
	sectionTooling       = "tooling"
	sectionDefaultBranch = "default_branch"
)

func translate(err error, declared declaredproject.Project) error {
	var wrong *create.FieldError
	if !errors.As(err, &wrong) {
		return err
	}
	switch wrong.Field() {
	case create.FieldKey, create.FieldName:
		return nameFault(wrong, declared)
	case create.FieldTargetPattern:
		return fmt.Errorf("%s: %w", sectionPattern, wrong.Cause())
	case create.FieldLanguages:
		return fmt.Errorf("%s: %w", sectionTooling, wrong.Cause())
	case create.FieldDefaultBranch:
		return loaddeclaration.NewFileError(sectionDefaultBranch, wrong.Cause())
	case create.FieldGate:
		return gateFault(wrong, declared)
	default:
		return err
	}
}

func nameFault(wrong *create.FieldError, declared declaredproject.Project) error {
	if !errors.Is(wrong.Cause(), create.ErrBlank) {
		return fmt.Errorf("%s: %w", sectionName, wrong.Cause())
	}
	if problem := declared.KeyProblem(); problem != nil {
		return fmt.Errorf("%s: %w", sectionName, problem)
	}
	return fmt.Errorf("%s: %w", sectionName, create.ErrBlank)
}

func gateFault(wrong *create.FieldError, declared declaredproject.Project) error {
	rules := declared.Gate()
	if wrong.Index() < 0 || wrong.Index() >= len(rules) {
		return fmt.Errorf("quality_gate: %w", wrong.Cause())
	}
	return fmt.Errorf("%s: %w", rules[wrong.Index()].Kind(), wrong.Cause())
}
