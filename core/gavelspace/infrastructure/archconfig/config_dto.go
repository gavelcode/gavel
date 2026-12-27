package archconfig

import "gopkg.in/yaml.v3"

type configDTO struct {
	Version      int                 `yaml:"version"`
	Module       string              `yaml:"module,omitempty"`
	Layers       map[string][]string `yaml:"layers"`
	Rules        []ruleDTO           `yaml:"rules,omitempty"`
	DetectCycles bool                `yaml:"detect_cycles,omitempty"`
	Generic      *genericDTO         `yaml:"generic,omitempty"`
	DDD          yaml.Node           `yaml:"ddd,omitempty"`
}
