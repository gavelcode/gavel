package initworkspace

type ArchitectureState string

const (
	ArchitectureCreated ArchitectureState = "created"
	ArchitectureKept    ArchitectureState = "kept"
	ArchitectureAbsent  ArchitectureState = "absent"
)

type ProjectSummary struct {
	Name      string
	Pattern   string
	Languages []string
}

type UncheckedLanguage struct {
	Language string
	Found    []string
	Reason   string
	Tools    []string
}

type Result struct {
	AlreadyDeclared     bool
	ConfigPath          string
	WrittenWithForce    string
	Name                string
	Projects            []ProjectSummary
	Aspects             []string
	Modules             []string
	ByHand              []string
	Modified            map[string]bool
	Architecture        ArchitectureState
	WithoutArchitecture []UncheckedLanguage
	ToolsLeftOut        []string
}
