package gavelconfig

type qualityGateDTO struct {
	Findings        *findingsRuleDTO        `yaml:"findings,omitempty"`
	Coverage        *coverageRuleDTO        `yaml:"coverage,omitempty"`
	NewCodeCoverage *newCodeCoverageRuleDTO `yaml:"new_code_coverage,omitempty"`
	Violations      *violationsRuleDTO      `yaml:"architecture_violations,omitempty"`
	License         *licenseRuleDTO         `yaml:"license,omitempty"`
}

func (gate *qualityGateDTO) writeEmpty(rule string) {
	switch rule {
	case "findings":
		gate.Findings = &findingsRuleDTO{}
	case "coverage":
		gate.Coverage = &coverageRuleDTO{}
	case "new_code_coverage":
		gate.NewCodeCoverage = &newCodeCoverageRuleDTO{}
	case "architecture_violations":
		gate.Violations = &violationsRuleDTO{}
	case "license":
		gate.License = &licenseRuleDTO{}
	}
}
