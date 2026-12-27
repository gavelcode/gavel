package architecture

import (
	"fmt"
	"strings"
)

type LayerDependency struct {
	sourceLayer string
	targetLayer string
	sourcePkg   string
	targetPkg   string
	file        string
	line        int
}

func NewLayerDependency(sourceLayer, targetLayer, sourcePkg, targetPkg, file string, line int) (LayerDependency, error) {
	required := []struct{ name, value string }{
		{"sourceLayer", sourceLayer},
		{"targetLayer", targetLayer},
		{"sourcePkg", sourcePkg},
		{"targetPkg", targetPkg},
	}
	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return LayerDependency{}, fmt.Errorf("%w: %s must not be empty", ErrInvalidLayerDependency, field.name)
		}
	}
	return LayerDependency{
		sourceLayer: sourceLayer,
		targetLayer: targetLayer,
		sourcePkg:   sourcePkg,
		targetPkg:   targetPkg,
		file:        file,
		line:        line,
	}, nil
}

func (dependency LayerDependency) SourceLayer() string { return dependency.sourceLayer }
func (dependency LayerDependency) TargetLayer() string { return dependency.targetLayer }
func (dependency LayerDependency) SourcePkg() string   { return dependency.sourcePkg }
func (dependency LayerDependency) TargetPkg() string   { return dependency.targetPkg }
func (dependency LayerDependency) File() string        { return dependency.file }
func (dependency LayerDependency) Line() int           { return dependency.line }

func (dependency LayerDependency) comesBefore(other LayerDependency) bool {
	if dependency.file != other.file {
		return dependency.file < other.file
	}
	if dependency.line != other.line {
		return dependency.line < other.line
	}
	if dependency.sourcePkg != other.sourcePkg {
		return dependency.sourcePkg < other.sourcePkg
	}
	return dependency.targetPkg < other.targetPkg
}

func (dependency LayerDependency) describe() string {
	return fmt.Sprintf("%s:%d imports %s", dependency.file, dependency.line, dependency.targetPkg)
}
