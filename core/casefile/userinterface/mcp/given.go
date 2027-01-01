package mcp

import (
	"encoding/json"
	"fmt"
)

func (input *JudgeInput) UnmarshalJSON(data []byte) error {
	type plain JudgeInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_judge: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_judge: %w", err)
	}
	return nil
}

func (input *FindingsInput) UnmarshalJSON(data []byte) error {
	type plain FindingsInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_findings: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_findings: %w", err)
	}
	return nil
}

func (input *ArchInput) UnmarshalJSON(data []byte) error {
	type plain ArchInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_arch: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_arch: %w", err)
	}
	return nil
}

func (input *CoverageInput) UnmarshalJSON(data []byte) error {
	type plain CoverageInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_coverage: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_coverage: %w", err)
	}
	return nil
}

func (input *LintFileInput) UnmarshalJSON(data []byte) error {
	type plain LintFileInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_lint_file: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_lint_file: %w", err)
	}
	return nil
}

func (input *TrendsInput) UnmarshalJSON(data []byte) error {
	type plain TrendsInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_trends: %w", err)
	}
	if err := input.given.Read(data); err != nil {
		return fmt.Errorf("read the inputs of gavel_trends: %w", err)
	}
	return nil
}
