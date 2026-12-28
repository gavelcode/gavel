package projectregistry

import (
	"errors"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaredproject"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/create"
)

const (
	sectionName          = "name"
	sectionPattern       = "pattern"
	sectionTooling       = "tooling"
	sectionDefaultBranch = "default_branch"
)

var errNoLetterOrDigit = failure.New("needs at least one letter or digit", failure.Validation)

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
		return loadgavelspace.NewFileError(sectionDefaultBranch, wrong.Cause())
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
	if strings.TrimSpace(declared.Name()) == "" {
		return fmt.Errorf("%s: %w", sectionName, create.ErrBlank)
	}
	return fmt.Errorf("%s: %w", sectionName, errNoLetterOrDigit)
}

func gateFault(wrong *create.FieldError, declared declaredproject.Project) error {
	rules := declared.Gate()
	if wrong.Index() < 0 || wrong.Index() >= len(rules) {
		return fmt.Errorf("quality_gate: %w", wrong.Cause())
	}
	return fmt.Errorf("%s: %w", rules[wrong.Index()].Kind(), wrong.Cause())
}
