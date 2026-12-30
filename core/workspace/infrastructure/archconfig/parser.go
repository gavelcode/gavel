package archconfig

import (
	"bytes"
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/usegavel/gavel/core/platform/infrastructure/yamldocument"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
)

func ParseFile(path string) (archpolicy.Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return archpolicy.Policy{}, fmt.Errorf("%w: %s: %w", ErrReadConfig, path, err)
	}
	return Parse(data)
}

func Parse(data []byte) (archpolicy.Policy, error) {
	if err := yamldocument.RefuseTokens(data); err != nil {
		return archpolicy.Policy{}, fmt.Errorf("%w: %w", ErrParseConfig, err)
	}
	var dto configDTO
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&dto); err != nil {
		return archpolicy.Policy{}, fmt.Errorf("%w: %w", ErrParseConfig, yamldocument.Describe(err))
	}
	if err := yamldocument.RefuseMore(decoder); err != nil {
		return archpolicy.Policy{}, fmt.Errorf("%w: %w", ErrParseConfig, err)
	}
	policy, err := mapToDomain(dto)
	if err != nil {

		return archpolicy.Policy{}, fmt.Errorf("%w: %w", ErrParseConfig, err)
	}
	return policy, nil
}

func mapToDomain(dto configDTO) (archpolicy.Policy, error) {
	layers, err := buildLayers(dto.Layers)
	if err != nil {
		return archpolicy.Policy{}, err
	}

	rules, err := buildRules(dto.Rules)
	if err != nil {
		return archpolicy.Policy{}, err
	}

	detectCycles := dto.DetectCycles || (dto.Generic != nil && dto.Generic.NoCircularDeps)

	policy, err := archpolicy.NewPolicy(layers, rules, detectCycles)
	if err != nil {
		return archpolicy.Policy{}, fmt.Errorf("build policy: %w", err)
	}
	return policy, nil
}

func buildLayers(raw map[string][]string) ([]archpolicy.Layer, error) {
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	layers := make([]archpolicy.Layer, 0, len(raw))
	for _, name := range names {
		layer, err := archpolicy.NewLayer(name, raw[name])
		if err != nil {
			return nil, fmt.Errorf("layer %q: %w", name, err)
		}
		layers = append(layers, layer)
	}
	return layers, nil
}

func buildRules(dtos []ruleDTO) ([]archpolicy.DenyRule, error) {
	rules := make([]archpolicy.DenyRule, 0, len(dtos))
	for i, dto := range dtos {
		rule, err := archpolicy.NewDenyRule(dto.Name, dto.Source, dto.Deny)
		if err != nil {
			return nil, fmt.Errorf("rules[%d]: %w", i, err)
		}
		rules = append(rules, rule)
	}
	return rules, nil
}
