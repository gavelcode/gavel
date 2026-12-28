package mcp

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type gateRule struct {
	Subtype     string             `json:"subtype"`
	Strategy    string             `json:"strategy,omitempty"`
	Thresholds  map[string]float64 `json:"thresholds,omitempty"`
	Forbidden   []string           `json:"forbidden,omitempty"`
	MinResolved *int               `json:"min_resolved,omitempty"`
	MinDelta    *float64           `json:"min_delta,omitempty"`
}

func describeRule(rule gateRule) string {
	var asks []string
	if rule.Strategy == "zero_tolerance" {
		asks = append(asks, "no new finding allowed")
	}
	names := make([]string, 0, len(rule.Thresholds))
	for name := range rule.Thresholds {
		names = append(names, name)
	}
	sort.Slice(names, func(a, b int) bool { return snakeCase(names[a]) < snakeCase(names[b]) })
	for _, name := range names {
		asks = append(asks, snakeCase(name)+" "+number(rule.Thresholds[name]))
	}
	if len(rule.Forbidden) > 0 {
		asks = append(asks, "forbidden: "+strings.Join(rule.Forbidden, ", "))
	}
	if rule.MinResolved != nil {
		asks = append(asks, fmt.Sprintf("min_resolved %d", *rule.MinResolved))
	}
	if rule.MinDelta != nil {
		asks = append(asks, "min_delta "+number(*rule.MinDelta))
	}
	if len(asks) == 0 {
		return rule.Subtype
	}
	return rule.Subtype + ": " + strings.Join(asks, ", ")
}

func number(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func snakeCase(name string) string {
	var out strings.Builder
	for index, character := range name {
		if unicode.IsUpper(character) {
			if index > 0 {
				out.WriteByte('_')
			}
			character = unicode.ToLower(character)
		}
		out.WriteRune(character)
	}
	return out.String()
}
