package declaredworkspace

import "context"

type Registrar interface {
	Register(ctx context.Context, request Request) (Workspace, error)
	Declared(ctx context.Context, request Request) ([]string, error)
}

type Request struct {
	Workspace     string
	ConfigPath    string
	Project       string
	ServerAddress string
	ServerToken   string
}

type Workspace struct {
	TenantID    string
	Gavelspace  string
	ServerURL   string
	ServerToken string
	Projects    []Project
}

type Project struct {
	ID              string
	Key             string
	Name            string
	TargetPattern   string
	ExcludePatterns []string
	DefaultBranch   string
	Languages       []string
	ToolSelection   map[string][]string
	GateRules       []GateRule
	BazelConfigs    []string
	Bridges         []Bridge
	CoverageOptions CoverageOptions
	DetectsCycles   bool
}

type CoverageOptions struct {
	TestSizeFilters       string
	TestTagFilters        string
	InstrumentationFilter string
}

type Bridge struct {
	Name        string
	Aspect      string
	SARIFSuffix string
	BuildFlags  []string
}

type GateRule struct {
	Subtype     string
	Strategy    string
	Thresholds  map[string]float64
	Forbidden   []string
	MinResolved *int
	MinDelta    *float64
}
