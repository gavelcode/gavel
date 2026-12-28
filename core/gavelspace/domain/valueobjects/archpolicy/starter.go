package archpolicy

import (
	"fmt"
	"iter"
	"slices"
	"strings"
)

const (
	domainLayer         = "domain"
	applicationLayer    = "application"
	infrastructureLayer = "infrastructure"
	userinterfaceLayer  = "userinterface"
	layersToCompare     = 2
)

var conventionalOrder = []string{domainLayer, applicationLayer, infrastructureLayer, userinterfaceLayer}

var conventionalLayers = map[string]map[string]string{
	"go": {
		domainLayer:         "internal/domain/...",
		applicationLayer:    "internal/application/...",
		infrastructureLayer: "internal/infrastructure/...",
		userinterfaceLayer:  "internal/userinterface/...",
	},
	"java": {
		domainLayer:         "src/main/java/**/domain/...",
		applicationLayer:    "src/main/java/**/application/...",
		infrastructureLayer: "src/main/java/**/infrastructure/...",
		userinterfaceLayer:  "src/main/java/**/userinterface/...",
	},
	"python":     sourceLayers(),
	"typescript": sourceLayers(),
	"rust":       sourceLayers(),
}

type conventionalRule struct {
	name   string
	source string
	deny   []string
}

var conventionalRules = []conventionalRule{
	{"domain-imports-nothing", domainLayer, []string{applicationLayer, infrastructureLayer, userinterfaceLayer}},
	{"application-imports-domain-only", applicationLayer, []string{infrastructureLayer, userinterfaceLayer}},
	{"infrastructure-no-application", infrastructureLayer, []string{applicationLayer, userinterfaceLayer}},
	{"userinterface-application-only", userinterfaceLayer, []string{domainLayer, infrastructureLayer}},
}

func sourceLayers() map[string]string {
	return map[string]string{
		domainLayer:         "src/domain/...",
		applicationLayer:    "src/application/...",
		infrastructureLayer: "src/infrastructure/...",
		userinterfaceLayer:  "src/userinterface/...",
	}
}

type Starter struct {
	policy  Policy
	covered []string
	claimed map[string]map[string]bool
}

func NewStarter(languages []string, folders iter.Seq[string]) (Starter, bool) {
	known := knownLanguages(languages)
	claimed := claimedByLanguage(known, folders)

	var covered []string
	for _, language := range known {
		if len(claimed[language]) >= layersToCompare {
			covered = append(covered, language)
		}
	}
	if len(covered) == 0 {
		return Starter{claimed: claimed}, false
	}

	patterns := make(map[string][]string, len(conventionalOrder))
	for _, language := range covered {
		for _, name := range conventionalOrder {
			if !claimed[language][name] {
				continue
			}
			value := conventionalLayers[language][name]
			if !slices.Contains(patterns[name], value) {
				patterns[name] = append(patterns[name], value)
			}
		}
	}

	layers := make([]Layer, 0, len(conventionalOrder))
	existing := make(map[string]bool, len(conventionalOrder))
	for _, name := range conventionalOrder {
		if len(patterns[name]) == 0 {
			continue
		}
		layer, err := NewLayer(name, patterns[name])
		if err != nil {
			return Starter{}, false
		}
		layers = append(layers, layer)
		existing[name] = true
	}

	rules := make([]DenyRule, 0, len(conventionalRules))
	for _, conventional := range conventionalRules {
		if !existing[conventional.source] {
			continue
		}
		deny := make([]string, 0, len(conventional.deny))
		for _, target := range conventional.deny {
			if existing[target] {
				deny = append(deny, target)
			}
		}
		if len(deny) == 0 {
			continue
		}
		rule, err := NewDenyRule(conventional.name, conventional.source, deny)
		if err != nil {
			return Starter{}, false
		}
		rules = append(rules, rule)
	}

	policy, err := NewPolicy(layers, rules, true)
	if err != nil {
		return Starter{}, false
	}
	return Starter{policy: policy, covered: covered, claimed: claimed}, true
}

func (s Starter) Policy() Policy { return s.policy }

func (s Starter) Covers(language string) bool { return slices.Contains(s.covered, language) }

type Absence struct {
	language string
	found    []string
}

func (s Starter) AbsenceOf(language string) Absence {
	var found []string
	for _, name := range conventionalOrder {
		if s.claimed[language][name] {
			found = append(found, conventionalLayers[language][name])
		}
	}
	return Absence{language: language, found: found}
}

func (a Absence) Found() []string { return slices.Clone(a.found) }

func (a Absence) Reason() string {
	known := ConventionOf(a.language).Folders()
	if len(known) == 0 {
		return "gavel knows no layer folders for " + a.language
	}
	listed := strings.Join(known, ", ")
	if len(a.found) == 0 {
		return fmt.Sprintf("none of the folders gavel knows is there (%s)", listed)
	}
	return fmt.Sprintf("only %s of the folders gavel knows is there, and %d are needed (%s)", strings.Join(a.found, ", "), layersToCompare, listed)
}

type Convention struct{ language string }

func ConventionOf(language string) Convention { return Convention{language: language} }

func (c Convention) Folders() []string {
	byLayer, known := conventionalLayers[c.language]
	if !known {
		return nil
	}
	folders := make([]string, 0, len(conventionalOrder))
	for _, name := range conventionalOrder {
		folders = append(folders, byLayer[name])
	}
	return folders
}

func knownLanguages(languages []string) []string {
	var known []string
	for _, language := range languages {
		if _, conventional := conventionalLayers[language]; conventional && !slices.Contains(known, language) {
			known = append(known, language)
		}
	}
	return known
}

func claimedByLanguage(languages []string, folders iter.Seq[string]) map[string]map[string]bool {
	claimed := make(map[string]map[string]bool, len(languages))
	for _, language := range languages {
		claimed[language] = make(map[string]bool, len(conventionalOrder))
	}
	total := len(languages) * len(conventionalOrder)
	found := 0
	for folder := range folders {
		for _, language := range languages {
			for _, name := range conventionalOrder {
				if claimed[language][name] || !pattern(conventionalLayers[language][name]).claims(folder) {
					continue
				}
				claimed[language][name] = true
				found++
			}
		}
		if found == total {
			break
		}
	}
	return claimed
}
