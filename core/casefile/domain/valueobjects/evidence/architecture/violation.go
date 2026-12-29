package architecture

import (
	"fmt"
	"strings"
)

type Violation struct {
	rule      string
	sourcePkg string
	targetPkg string
	message   string
	layers    Layers
}

type ViolationOption func(*Violation)

func BetweenLayers(source, target string) ViolationOption {
	return func(violation *Violation) { violation.layers = LayersBetween(source, target) }
}

func NewViolation(rule, sourcePkg, targetPkg, message string, opts ...ViolationOption) (Violation, error) {
	if strings.TrimSpace(rule) == "" {
		return Violation{}, fmt.Errorf("%w: rule must not be empty", ErrInvalidViolation)
	}
	if strings.TrimSpace(sourcePkg) == "" {
		return Violation{}, fmt.Errorf("%w: source_pkg must not be empty", ErrInvalidViolation)
	}
	if strings.TrimSpace(message) == "" {
		return Violation{}, fmt.Errorf("%w: message must not be empty", ErrInvalidViolation)
	}

	made := Violation{
		rule:      rule,
		sourcePkg: sourcePkg,
		targetPkg: targetPkg,
		message:   message,
	}
	for _, opt := range opts {
		opt(&made)
	}
	if made.layers.isHalfStated() {
		return Violation{}, fmt.Errorf("%w: sourceLayer and targetLayer go together", ErrInvalidViolation)
	}
	if !made.layers.AreStated() {
		made.layers = Layers{}
	}
	return made, nil
}

func (av Violation) Rule() string      { return av.rule }
func (av Violation) SourcePkg() string { return av.sourcePkg }
func (av Violation) TargetPkg() string { return av.targetPkg }
func (av Violation) Message() string   { return av.message }

func (av Violation) SourceDirectory() (string, bool) {
	if av.rule == CycleRule {
		return "", false
	}
	if strings.Contains(av.sourcePkg, "/") {
		return av.sourcePkg, true
	}
	if av.sourcePkg == "." || strings.Contains(av.sourcePkg, ".") {
		return "", false
	}
	return av.sourcePkg, true
}

func (av Violation) Layers() Layers { return av.layers }

func (av Violation) ID() string {
	return NewViolationID(av.rule, av.sourcePkg, av.targetPkg, av.layers).String()
}

func (av Violation) FormerID() (ViolationID, bool) {
	if !av.layers.AreStated() {
		return ViolationID{}, false
	}
	return NewViolationID(av.rule, av.layers.source, av.layers.target, Layers{}), true
}
