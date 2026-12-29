package gavelconfig

import (
	"fmt"
	"math"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/project/application/gateinput"
)

type limitsDocument struct {
	Projects []struct {
		Name string `yaml:"name"`
		Gate struct {
			Findings   map[string]yaml.Node `yaml:"findings"`
			Violations map[string]yaml.Node `yaml:"architecture_violations"`
		} `yaml:"quality_gate"`
	} `yaml:"projects"`
}

var wholeLimits = map[string][]string{
	"findings":                {"max_error", "max_warning", "max_note", "min_resolved"},
	"architecture_violations": {"max", "min_resolved"},
}

func refuseFractionalLimits(data []byte) error {
	var document limitsDocument
	if err := yaml.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("read the limits of the gates: %w", err)
	}
	for index, project := range document.Projects {
		rules := map[string]map[string]yaml.Node{"findings": project.Gate.Findings, "architecture_violations": project.Gate.Violations}
		for _, rule := range []string{"findings", "architecture_violations"} {
			for _, limit := range wholeLimits[rule] {
				node, given := rules[rule][limit]
				if !given {
					continue
				}
				var value float64
				if err := node.Decode(&value); err != nil || value == math.Trunc(value) {
					continue
				}
				if _, err := gateinput.CountOf(limit, value); err != nil {
					return fmt.Errorf("projects[%d] %q: %s: %w", index, project.Name, rule, err)
				}
			}
		}
	}
	return nil
}
