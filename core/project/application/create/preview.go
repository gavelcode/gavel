package create

type Draft struct {
	Key           string
	DefaultBranch string
	Languages     []string
	GateRules     []GateRule
}

type GateRule struct {
	Subtype     string
	Strategy    string
	Thresholds  map[string]float64
	Forbidden   []string
	MinResolved *int
	MinDelta    *float64
}

func Preview(cmd Command) (Draft, error) {
	project, err := born(cmd)
	if err != nil {
		return Draft{}, err
	}
	languages := make([]string, 0, len(project.Languages()))
	for _, adopted := range project.Languages() {
		languages = append(languages, adopted.String())
	}
	rules := project.GatePolicy().Rules()
	gateRules := make([]GateRule, 0, len(rules))
	for _, rule := range rules {
		gateRules = append(gateRules, GateRule{
			Subtype:     rule.Subtype(),
			Strategy:    rule.Strategy(),
			Thresholds:  rule.Thresholds(),
			Forbidden:   rule.Forbidden(),
			MinResolved: rule.MinResolved(),
			MinDelta:    rule.MinDelta(),
		})
	}
	return Draft{
		Key:           project.Key().String(),
		DefaultBranch: project.DefaultBranch().String(),
		Languages:     languages,
		GateRules:     gateRules,
	}, nil
}
