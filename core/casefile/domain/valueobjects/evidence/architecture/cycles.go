package architecture

import (
	"fmt"
	"slices"
	"strings"
)

const CycleRule = "detect_cycles"

func CyclesOf(dependencies []LayerDependency) ([]Violation, error) {
	graph := newLayerGraph(dependencies)
	var violations []Violation
	for _, group := range graph.groupsInACircle() {
		violation, err := NewViolation(CycleRule, strings.Join(group, ","), "", graph.describe(group))
		if err != nil {
			return nil, fmt.Errorf("report the circle of layers %s: %w", strings.Join(group, ", "), err)
		}
		violations = append(violations, violation)
	}
	return violations, nil
}

type layerPair struct {
	source string
	target string
}

type layerGraph struct {
	firstImport map[layerPair]LayerDependency
	targets     map[string][]string
	layers      []string
}

func newLayerGraph(dependencies []LayerDependency) layerGraph {
	graph := layerGraph{firstImport: make(map[layerPair]LayerDependency), targets: make(map[string][]string)}
	known := make(map[string]struct{})
	for _, dependency := range dependencies {
		if dependency.sourceLayer == dependency.targetLayer {
			continue
		}
		pair := layerPair{source: dependency.sourceLayer, target: dependency.targetLayer}
		held, seen := graph.firstImport[pair]
		if !seen {
			graph.targets[pair.source] = append(graph.targets[pair.source], pair.target)
		}
		if !seen || dependency.comesBefore(held) {
			graph.firstImport[pair] = dependency
		}
		known[pair.source] = struct{}{}
		known[pair.target] = struct{}{}
	}
	for layer := range known {
		graph.layers = append(graph.layers, layer)
	}
	slices.Sort(graph.layers)
	for layer := range graph.targets {
		slices.Sort(graph.targets[layer])
	}
	return graph
}

func (graph layerGraph) reachableFrom(start string) map[string]struct{} {
	reached := make(map[string]struct{})
	pending := slices.Clone(graph.targets[start])
	for len(pending) > 0 {
		layer := pending[0]
		pending = pending[1:]
		if _, seen := reached[layer]; seen {
			continue
		}
		reached[layer] = struct{}{}
		pending = append(pending, graph.targets[layer]...)
	}
	return reached
}

func (graph layerGraph) groupsInACircle() [][]string {
	reachable := make(map[string]map[string]struct{}, len(graph.layers))
	for _, layer := range graph.layers {
		reachable[layer] = graph.reachableFrom(layer)
	}
	placed := make(map[string]struct{})
	var groups [][]string
	for _, layer := range graph.layers {
		if _, done := placed[layer]; done {
			continue
		}
		if _, circular := reachable[layer][layer]; !circular {
			continue
		}
		group := []string{layer}
		for _, other := range graph.layers {
			_, forward := reachable[layer][other]
			_, backward := reachable[other][layer]
			if other != layer && forward && backward {
				group = append(group, other)
			}
		}
		slices.Sort(group)
		for _, member := range group {
			placed[member] = struct{}{}
		}
		groups = append(groups, group)
	}
	return groups
}

func (graph layerGraph) stepsAround(group []string) []string {
	start := group[0]
	inGroup := make(map[string]struct{}, len(group))
	for _, member := range group {
		inGroup[member] = struct{}{}
	}
	cameFrom := map[string]string{}
	pending := []string{start}
	visited := map[string]struct{}{}
	for len(pending) > 0 {
		layer := pending[0]
		pending = pending[1:]
		for _, next := range graph.targets[layer] {
			if _, member := inGroup[next]; !member {
				continue
			}
			if next == start {
				return graph.pathBack(cameFrom, layer)
			}
			if _, seen := visited[next]; seen {
				continue
			}
			visited[next] = struct{}{}
			cameFrom[next] = layer
			pending = append(pending, next)
		}
	}
	return nil
}

func (graph layerGraph) pathBack(cameFrom map[string]string, last string) []string {
	path := []string{last}
	for {
		before, known := cameFrom[path[len(path)-1]]
		if !known {
			break
		}
		path = append(path, before)
	}
	slices.Reverse(path)
	return append(path, path[0])
}

func (graph layerGraph) describe(group []string) string {
	path := graph.stepsAround(group)
	steps := make([]string, 0, len(path))
	for position := 0; position+1 < len(path); position++ {
		dependency := graph.firstImport[layerPair{source: path[position], target: path[position+1]}]
		steps = append(steps, fmt.Sprintf("%s -> %s (%s)", path[position], path[position+1], dependency.describe()))
	}
	return fmt.Sprintf("layers %s depend on one another in a circle: %s", strings.Join(group, ", "), strings.Join(steps, ", "))
}
