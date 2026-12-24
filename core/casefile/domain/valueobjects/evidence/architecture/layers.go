package architecture

import "strings"

type Layers struct {
	source string
	target string
}

func LayersBetween(source, target string) Layers {
	return Layers{source: source, target: target}
}

func (layers Layers) Source() string { return layers.source }

func (layers Layers) Target() string { return layers.target }

func (layers Layers) AreStated() bool {
	return strings.TrimSpace(layers.source) != "" && strings.TrimSpace(layers.target) != ""
}

func (layers Layers) isHalfStated() bool {
	return !layers.AreStated() && (strings.TrimSpace(layers.source) != "" || strings.TrimSpace(layers.target) != "")
}
