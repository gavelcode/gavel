package archpolicy

import (
	"fmt"
	"iter"
	"slices"
	"strings"
)

type Policy struct {
	layers       []Layer
	denyRules    []DenyRule
	detectCycles bool
	libraries    []string
}

func NewPolicy(layers []Layer, denyRules []DenyRule, detectCycles bool) (Policy, error) {
	if len(layers) == 0 {
		return Policy{}, fmt.Errorf("%w: at least one layer required", ErrInvalidPolicy)
	}
	if err := validateNoDuplicateLayerNames(layers); err != nil {
		return Policy{}, err
	}
	if err := validateNoSharedPattern(layers); err != nil {
		return Policy{}, err
	}
	layerNames := buildLayerNameSet(layers)
	if err := validateRulesReferenceExistingLayers(denyRules, layerNames); err != nil {
		return Policy{}, err
	}

	copiedLayers := make([]Layer, len(layers))
	copy(copiedLayers, layers)
	copiedRules := make([]DenyRule, len(denyRules))
	copy(copiedRules, denyRules)

	return Policy{
		layers:       copiedLayers,
		denyRules:    copiedRules,
		detectCycles: detectCycles,
	}, nil
}

func (p Policy) Layers() []Layer {
	copied := make([]Layer, len(p.layers))
	copy(copied, p.layers)
	return copied
}

func (p Policy) DenyRules() []DenyRule {
	copied := make([]DenyRule, len(p.denyRules))
	copy(copied, p.denyRules)
	return copied
}

func (p Policy) DetectCycles() bool {
	return p.detectCycles
}

func validateNoDuplicateLayerNames(layers []Layer) error {
	seen := make(map[string]bool, len(layers))
	for _, l := range layers {
		if seen[l.name] {
			return fmt.Errorf("%w: duplicate layer name %q", ErrInvalidPolicy, l.name)
		}
		seen[l.name] = true
	}
	return nil
}

func validateNoSharedPattern(layers []Layer) error {
	claimedBy := make(map[string]string)
	for _, layer := range layers {
		for _, value := range layer.patterns {
			if first, claimed := claimedBy[value]; claimed && first != layer.name {
				return fmt.Errorf("%w: pattern %q is claimed by the layers %q and %q, and a folder would belong to both", ErrInvalidPolicy, value, first, layer.name)
			}
			claimedBy[value] = layer.name
		}
	}
	return nil
}

func buildLayerNameSet(layers []Layer) map[string]bool {
	set := make(map[string]bool, len(layers))
	for _, l := range layers {
		set[l.name] = true
	}
	return set
}

func validateRulesReferenceExistingLayers(rules []DenyRule, layerNames map[string]bool) error {
	for _, denyRule := range rules {
		if !layerNames[denyRule.source] {
			return fmt.Errorf("%w: rule %q references unknown source layer %q", ErrInvalidPolicy, denyRule.name, denyRule.source)
		}
		for _, d := range denyRule.deny {
			if !layerNames[d] {
				return fmt.Errorf("%w: rule %q denies unknown layer %q", ErrInvalidPolicy, denyRule.name, d)
			}
			if d == denyRule.source {
				return fmt.Errorf("%w: rule %q denies its own source layer %q", ErrInvalidPolicy, denyRule.name, d)
			}
		}
	}
	return nil
}

func (p Policy) LibraryLayers() []string {
	return slices.Clone(p.libraries)
}

func (p Policy) AppliedTo(folders iter.Seq[string]) (Policy, error) {
	unclaimed := make(map[int]bool, len(p.layers))
	pointsInside := make(map[int]bool, len(p.layers))
	for index := range p.layers {
		unclaimed[index] = true
	}
	for folder := range folders {
		for index := range unclaimed {
			layer := p.layers[index]
			if layer.Claims(folder) {
				delete(unclaimed, index)
				continue
			}
			if !pointsInside[index] && layer.startsIn(folder) {
				pointsInside[index] = true
			}
		}
		if len(unclaimed) == 0 {
			break
		}
	}

	var libraries []string
	var missing []Layer
	for index, layer := range p.layers {
		if !unclaimed[index] {
			continue
		}
		if p.isLibraryCandidate(layer.name) && !pointsInside[index] {
			libraries = append(libraries, layer.name)
			continue
		}
		missing = append(missing, layer)
	}
	if len(missing) > 0 {
		slices.SortFunc(missing, func(a, b Layer) int { return strings.Compare(a.name, b.name) })
		described := make([]string, 0, len(missing))
		for _, layer := range missing {
			described = append(described, layer.name+" ("+strings.Join(layer.patterns, ", ")+")")
		}
		return Policy{}, fmt.Errorf("%w: %s", ErrLayerWithoutFolder, strings.Join(described, ", "))
	}
	slices.Sort(libraries)
	applied := p
	applied.libraries = libraries
	return applied, nil
}

func (p Policy) isLibraryCandidate(name string) bool {
	denied := false
	for _, rule := range p.denyRules {
		if rule.source == name {
			return false
		}
		if slices.Contains(rule.deny, name) {
			denied = true
		}
	}
	return denied
}
