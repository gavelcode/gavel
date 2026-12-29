package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type given struct {
	empty []string
}

func (g *given) read(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("read the inputs: %w", err)
	}
	g.empty = nil
	for name, value := range raw {
		var text string
		if json.Unmarshal(value, &text) == nil && strings.TrimSpace(text) == "" {
			g.empty = append(g.empty, name)
		}
	}
	sort.Strings(g.empty)
	return nil
}

func (g given) refuse() error {
	if len(g.empty) == 0 {
		return nil
	}
	return fmt.Errorf("'%s' is empty: omit it to mean the default, or say what it is", g.empty[0])
}

func (input *JudgeInput) UnmarshalJSON(data []byte) error {
	type plain JudgeInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_judge: %w", err)
	}
	return input.given.read(data)
}

func (input *FindingsInput) UnmarshalJSON(data []byte) error {
	type plain FindingsInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_findings: %w", err)
	}
	return input.given.read(data)
}

func (input *ArchInput) UnmarshalJSON(data []byte) error {
	type plain ArchInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_arch: %w", err)
	}
	return input.given.read(data)
}

func (input *CoverageInput) UnmarshalJSON(data []byte) error {
	type plain CoverageInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_coverage: %w", err)
	}
	return input.given.read(data)
}

func (input *LintFileInput) UnmarshalJSON(data []byte) error {
	type plain LintFileInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_lint_file: %w", err)
	}
	return input.given.read(data)
}

func (input *TrendsInput) UnmarshalJSON(data []byte) error {
	type plain TrendsInput
	if err := json.Unmarshal(data, (*plain)(input)); err != nil {
		return fmt.Errorf("read the inputs of gavel_trends: %w", err)
	}
	return input.given.read(data)
}
