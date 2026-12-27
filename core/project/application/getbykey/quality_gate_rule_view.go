package getbykey

type QualityGateRuleView struct {
	Subtype      string
	StrategyType string
	Thresholds   map[string]float64
	Forbidden    []string
	MinResolved  *int
	MinDelta     *float64
}
