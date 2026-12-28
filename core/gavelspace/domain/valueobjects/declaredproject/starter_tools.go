package declaredproject

import "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"

type ToolCandidates []string

func (candidates ToolCandidates) ForStarter(withLayers bool) []string {
	var tools []string
	for _, tool := range candidates {
		if analysisplan.Tool(tool).ReadsArchitectureFile() && !withLayers {
			continue
		}
		tools = append(tools, tool)
	}
	return tools
}
