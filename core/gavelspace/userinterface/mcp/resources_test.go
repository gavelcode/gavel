package mcp_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadConfig_FormatsOutput(t *testing.T) {
	configJSON := `{
		"config_path": "/workspace/.gavel/gavel.yaml",
		"gavelspace": "my-monorepo",
		"server": "https://gavel.example.com",
		"projects": [
			{
				"name": "core",
				"pattern": "//core/...",
				"languages": ["go"],
				"quality_gate": {"rules": [{"subtype": "code_quality"}, {"subtype": "coverage"}]}
			}
		]
	}`
	cli := fakeCLI(t, configJSON)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	require.Len(t, result.Contents, 1)
	text := result.Contents[0].Text
	assert.Contains(t, text, "gavel.yaml")
	assert.Contains(t, text, "my-monorepo")
	assert.Contains(t, text, "core")
	assert.Contains(t, text, "//core/...")
	assert.Contains(t, text, "go")
	assert.Contains(t, text, "2 rules")
	assert.Contains(t, text, "code_quality")
	assert.Contains(t, text, "coverage")
	assert.Contains(t, text, "https://gavel.example.com")
}

func TestReadConfig_NoGavelspaceOrServer(t *testing.T) {
	configJSON := `{"config_path": "/ws/gavel.yaml", "projects": []}`
	cli := fakeCLI(t, configJSON)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "Projects: 0")
	assert.NotContains(t, text, "Gavelspace")
	assert.NotContains(t, text, "Server")
}

func TestReadConfig_NotJSON_SaysWhatTheCommandSaid(t *testing.T) {
	cli := fakeCLI(t, "not json at all")

	_, err := read(t, cli, "gavel://config")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not json at all")
	assert.NotContains(t, err.Error(), "invalid character")
}

func TestReadProjects_FormatsOutput(t *testing.T) {
	projectsJSON := `{"projects": [
		{"name": "core", "pattern": "//core/...", "languages": ["go"], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 10, "violations_count": 2}},
		{"name": "web", "pattern": "//apps/web/...", "languages": ["typescript"], "quality_gate": {"rules": []}, "baseline": {"findings_count": 0, "violations_count": 0}}
	]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "Projects (2)")
	assert.Contains(t, text, "core")
	assert.Contains(t, text, "//core/...")
	assert.Contains(t, text, "go")
	assert.Contains(t, text, "1 rules")
	assert.Contains(t, text, "web")
	assert.Contains(t, text, "typescript")
}

func TestReadProjects_EmptyList(t *testing.T) {
	cli := fakeCLI(t, `{"projects": []}`)

	result, err := read(t, cli, "gavel://projects")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "Projects (0)")
}

func TestReadQualityGate_ReturnsRules(t *testing.T) {
	projectsJSON := `{"projects": [
		{"name": "core", "pattern": "//core/...", "languages": ["go"], "quality_gate": {"rules": [{"subtype": "code_quality"}, {"subtype": "coverage"}, {"subtype": "architecture"}]}, "baseline": {}}
	]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects/core/quality-gate")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "Quality Gate — core")
	assert.Contains(t, text, "code_quality")
	assert.Contains(t, text, "coverage")
	assert.Contains(t, text, "architecture")
}

func TestReadQualityGate_NoRules(t *testing.T) {
	projectsJSON := `{"projects": [{"name": "empty", "pattern": "//...", "languages": [], "quality_gate": {"rules": []}, "baseline": {}}]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects/empty/quality-gate")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "No quality gate rules")
}

func TestReadQualityGate_ProjectNotFound(t *testing.T) {
	cli := fakeCLI(t, `{"projects": []}`)

	_, err := read(t, cli, "gavel://projects/missing/quality-gate")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestReadBaseline_WithData(t *testing.T) {
	projectsJSON := `{"projects": [{"name": "core", "pattern": "//core/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 42, "violations_count": 5}}]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "Baseline — core")
	assert.Contains(t, text, "Findings fingerprints: 42")
	assert.Contains(t, text, "Architecture violations: 5")
}

func TestReadBaseline_NoBaseline(t *testing.T) {
	projectsJSON := `{"projects": [{"name": "new", "pattern": "//...", "languages": [], "quality_gate": {"rules": []}, "baseline": {"findings_count": 0, "violations_count": 0}}]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects/new/baseline")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "No baseline data")
}

func TestReadBaseline_ProjectNotFound(t *testing.T) {
	cli := fakeCLI(t, `{"projects": []}`)

	_, err := read(t, cli, "gavel://projects/ghost/baseline")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestReadConfig_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := read(t, cli, "gavel://config")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run gavel config")
}

func TestReadProjects_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := read(t, cli, "gavel://projects")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run gavel projects")
}

func TestReadQualityGate_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := read(t, cli, "gavel://projects/core/quality-gate")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run gavel projects")
}

func TestReadBaseline_CLIError(t *testing.T) {
	cli := failingCLI(t)
	_, err := read(t, cli, "gavel://projects/core/baseline")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run gavel projects")
}

func TestReadProjects_InvalidJSON(t *testing.T) {
	cli := fakeCLI(t, "broken json")
	_, err := read(t, cli, "gavel://projects")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "broken json")
	assert.NotContains(t, err.Error(), "invalid character")
}

func TestReadQualityGate_SkipsNonMatchingProjects(t *testing.T) {
	projectsJSON := `{"projects": [
		{"name": "alpha", "pattern": "//alpha/...", "languages": [], "quality_gate": {"rules": [{"subtype": "findings"}]}, "baseline": {}},
		{"name": "beta", "pattern": "//beta/...", "languages": [], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {}}
	]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects/beta/quality-gate")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "beta")
	assert.Contains(t, result.Contents[0].Text, "coverage")
}

func TestReadBaseline_SkipsNonMatchingProjects(t *testing.T) {
	projectsJSON := `{"projects": [
		{"name": "alpha", "pattern": "//alpha/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {"findings_count": 0, "violations_count": 0}},
		{"name": "beta", "pattern": "//beta/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 10, "violations_count": 3}}
	]}`
	cli := fakeCLI(t, projectsJSON)

	result, err := read(t, cli, "gavel://projects/beta/baseline")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "beta")
	assert.Contains(t, result.Contents[0].Text, "Findings fingerprints: 10")
}

const serverProjectsJSON = `{"server":"https://gavel.example","projects": [{"name": "core", "pattern": "//core/...", "languages": [], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 42, "violations_count": 5}}]}`

func TestReadQualityGate_WithAServerSaysThatTheServersGateIsTheOneThatJudges(t *testing.T) {
	result, err := read(t, fakeCLI(t, serverProjectsJSON), "gavel://projects/core/quality-gate")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "https://gavel.example")
	assert.Contains(t, text, "judges with the quality gate that the server has decided")
	assert.Contains(t, text, "if the server has none decided, with the rules below, which come from gavel.yaml")
	assert.Contains(t, text, "never ask the server")
	assert.NotContains(t, text, "not the ones that judge")
}

func TestReadProjects_WithAServerSaysWhichGateJudges(t *testing.T) {
	result, err := read(t, fakeCLI(t, serverProjectsJSON), "gavel://projects")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "A server is configured (https://gavel.example)")
	assert.Contains(t, text, "if the server has none decided, with the rules below, which come from gavel.yaml")
}

func TestReadProjects_WithoutAServerSaysNothingAboutOne(t *testing.T) {
	result, err := read(t, fakeCLI(t, `{"projects":[{"name":"core","pattern":"//core/...","languages":[],"quality_gate":{"rules":[]},"baseline":{}}]}`), "gavel://projects")

	require.NoError(t, err)
	assert.NotContains(t, result.Contents[0].Text, "server")
}

func TestReadBaseline_WithAServerSaysThatTheServersBaselineIsTheOneThatJudges(t *testing.T) {
	result, err := read(t, fakeCLI(t, serverProjectsJSON), "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "https://gavel.example")
	assert.Contains(t, text, "judges against the baseline of that server")
	assert.Contains(t, text, "local copy")
}

func TestReadQualityGateAndBaseline_WithoutAServerSayNothingAboutOne(t *testing.T) {
	projectsJSON := `{"projects": [{"name": "core", "pattern": "//core/...", "languages": [], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 1, "violations_count": 0}}]}`

	gate, err := read(t, fakeCLI(t, projectsJSON), "gavel://projects/core/quality-gate")
	require.NoError(t, err)
	baseline, err := read(t, fakeCLI(t, projectsJSON), "gavel://projects/core/baseline")
	require.NoError(t, err)

	assert.NotContains(t, gate.Contents[0].Text, "server")
	assert.NotContains(t, baseline.Contents[0].Text, "server")
}

func TestReadConfig_SaysAnArchitectureThatCannotBeUsed(t *testing.T) {
	cli := fakeCLI(t, `{"config_path": "/ws/gavel.yaml", "architecture_error": "field deny_rules not found", "architecture_stops": "gavel judge does not run until it is fixed", "projects": []}`)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "architecture.yml cannot be used")
	assert.Contains(t, text, "gavel judge does not run until it is fixed")
	assert.NotContains(t, text, "no architecture rule is checked")
	assert.Contains(t, text, "deny_rules")
}

func TestReadConfig_SaysWhichProjectsAnArchitectureThatCannotBeUsedStops(t *testing.T) {
	cli := fakeCLI(t, `{"config_path": "/ws/gavel.yaml", "architecture_error": "it does not exist, and project \"api\" selects archtest", "architecture_stops": "gavel judge does not run for api until it is fixed, nor without --project; the other projects can be judged one at a time with --project", "unjudgeable_projects": ["api"], "projects": [{"name": "api", "pattern": "//api/...", "languages": [], "quality_gate": {"rules": []}}, {"name": "web", "pattern": "//web/...", "languages": [], "quality_gate": {"rules": []}}]}`)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "gavel judge does not run for api until it is fixed, nor without --project")
	assert.Contains(t, text, "the other projects can be judged one at a time with --project")
}

func TestReadConfig_SaysThatEveryProjectIsStopped(t *testing.T) {
	cli := fakeCLI(t, `{"config_path": "/ws/gavel.yaml", "architecture_error": "field deny_rules not found", "architecture_stops": "gavel judge does not run for any project until it is fixed", "unjudgeable_projects": ["api", "web"], "projects": [{"name": "api", "pattern": "//api/...", "languages": [], "quality_gate": {"rules": []}}, {"name": "web", "pattern": "//web/...", "languages": [], "quality_gate": {"rules": []}}]}`)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "gavel judge does not run for any project until it is fixed")
}

func TestReadProjects_SaysWhichProjectsAnArchitectureThatCannotBeUsedStops(t *testing.T) {
	cli := fakeCLI(t, `{"architecture_error": "it does not exist", "architecture_stops": "gavel judge does not run for api, core until it is fixed, nor without --project; the other projects can be judged one at a time with --project", "unjudgeable_projects": ["api", "core"], "projects": [{"name": "api", "pattern": "//api/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {}}, {"name": "core", "pattern": "//core/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {}}, {"name": "web", "pattern": "//web/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {}}]}`)

	result, err := read(t, cli, "gavel://projects")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "gavel judge does not run for api, core until it is fixed, nor without --project")
}

func TestReadProjects_SaysAnArchitectureThatCannotBeUsed(t *testing.T) {
	cli := fakeCLI(t, `{"architecture_error": "field deny_rules not found", "architecture_stops": "gavel judge does not run until it is fixed", "projects": []}`)

	result, err := read(t, cli, "gavel://projects")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "architecture.yml cannot be used")
	assert.Contains(t, text, "gavel judge does not run until it is fixed")
	assert.NotContains(t, text, "no architecture rule is checked")
	assert.Contains(t, text, "deny_rules")
}

func TestReadConfigAndProjects_WithAUsableArchitectureSayNothingAboutIt(t *testing.T) {
	configResult, err := read(t, fakeCLI(t, `{"config_path": "/ws/gavel.yaml", "projects": []}`), "gavel://config")
	require.NoError(t, err)
	projectsResult, err := read(t, fakeCLI(t, `{"projects": []}`), "gavel://projects")
	require.NoError(t, err)

	assert.NotContains(t, configResult.Contents[0].Text, "architecture")
	assert.NotContains(t, projectsResult.Contents[0].Text, "architecture")
}

func TestReadQualityGate_DecodesWhatTheURIEscaped(t *testing.T) {
	cases := map[string]string{
		"gavel://projects/my%20project/quality-gate": "my project",
		"gavel://projects/caf%C3%A9/quality-gate":    "café",
		"gavel://projects/a%2Fb/quality-gate":        "a/b",
		"gavel://projects/100%25/quality-gate":       "100%",
		"gavel://projects/plain/quality-gate":        "plain",
	}
	for uri, name := range cases {
		projectsJSON := fmt.Sprintf(`{"projects": [{"name": %q, "pattern": "//a/...", "languages": [], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {}}]}`, name)

		result, err := read(t, fakeCLI(t, projectsJSON), uri)

		require.NoError(t, err, uri)
		assert.Contains(t, result.Contents[0].Text, "Quality Gate — "+name, uri)
	}
}

func TestReadQualityGateAndBaseline_FindAProjectWhoseNameNeedsEscaping(t *testing.T) {
	projectsJSON := `{"projects": [{"name": "my café", "pattern": "//a/...", "languages": ["go"], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 3, "violations_count": 1}}]}`

	gate, err := read(t, fakeCLI(t, projectsJSON), "gavel://projects/my%20caf%C3%A9/quality-gate")
	require.NoError(t, err)
	baseline, err := read(t, fakeCLI(t, projectsJSON), "gavel://projects/my%20caf%C3%A9/baseline")
	require.NoError(t, err)

	assert.Contains(t, gate.Contents[0].Text, "coverage")
	assert.Contains(t, baseline.Contents[0].Text, "Findings fingerprints: 3")
}

const demandingGateJSON = `{
	"name": "core", "pattern": "//core/...", "languages": ["go"], "baseline": {},
	"quality_gate": {"rules": [
		{"subtype": "code_quality", "thresholds": {"max_warning": 10, "max_error": 0}, "min_resolved": 3},
		{"subtype": "coverage", "thresholds": {"min": 90.5}, "min_delta": 0},
		{"subtype": "new_code_coverage", "thresholds": {"min": 0.5}},
		{"subtype": "license", "forbidden": ["GPL-3.0", "AGPL-3.0"]},
		{"subtype": "violations"}
	]}
}`

func TestReadQualityGate_SaysWhatEachRuleAsksFor(t *testing.T) {
	cli := fakeCLI(t, `{"projects": [`+demandingGateJSON+`]}`)

	result, err := read(t, cli, "gavel://projects/core/quality-gate")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "- code_quality: max_error 0, max_warning 10, min_resolved 3\n")
	assert.Contains(t, text, "- coverage: min 90.5, min_delta 0\n")
	assert.Contains(t, text, "- new_code_coverage: min 0.5\n")
	assert.Contains(t, text, "- license: forbidden: GPL-3.0, AGPL-3.0\n")
	assert.Contains(t, text, "- violations\n")
}

func TestReadQualityGate_ARuleWithoutLimitsAllowsNoNewFinding(t *testing.T) {
	cli := fakeCLI(t, `{"projects": [{"name": "core", "pattern": "//core/...", "languages": [], "baseline": {}, "quality_gate": {"rules": [{"subtype": "code_quality", "strategy": "zero_tolerance"}]}}]}`)

	result, err := read(t, cli, "gavel://projects/core/quality-gate")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "- code_quality: no new finding allowed\n")
}

func TestReadConfig_ARuleWithoutLimitsAllowsNoNewFinding(t *testing.T) {
	cli := fakeCLI(t, `{"config_path": "/ws/gavel.yaml", "projects": [{"name": "core", "pattern": "//core/...", "languages": [], "quality_gate": {"rules": [{"subtype": "code_quality", "strategy": "zero_tolerance"}]}}]}`)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "    - code_quality: no new finding allowed\n")
}

func TestReadConfig_SaysWhatEachRuleAsksFor(t *testing.T) {
	cli := fakeCLI(t, `{"config_path": "/ws/gavel.yaml", "projects": [`+demandingGateJSON+`]}`)

	result, err := read(t, cli, "gavel://config")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "    - code_quality: max_error 0, max_warning 10, min_resolved 3\n")
	assert.Contains(t, text, "    - license: forbidden: GPL-3.0, AGPL-3.0\n")
	assert.Contains(t, text, "    - violations\n")
}

func TestReadConfig_WithAServerSaysThatTheServersGateIsTheOneThatJudges(t *testing.T) {
	result, err := read(t, fakeCLI(t, `{"config_path":"/w/.gavel/gavel.yaml","server":"https://gavel.example","projects":[{"name":"core","pattern":"//core/...","languages":[],"quality_gate":{"rules":[{"subtype":"coverage"}]}}]}`), "gavel://config")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "A server is configured (https://gavel.example)")
	assert.Contains(t, text, "judges with the quality gate that the server has decided")
}

func TestReadConfig_WithoutAServerSaysNothingAboutOne(t *testing.T) {
	result, err := read(t, fakeCLI(t, `{"config_path":"/w/.gavel/gavel.yaml","projects":[]}`), "gavel://config")

	require.NoError(t, err)
	assert.NotContains(t, result.Contents[0].Text, "server")
}

func TestReadBaseline_ACleanBaselineIsNotAMissingOne(t *testing.T) {
	result, err := read(t, fakeCLI(t, `{"projects":[{"name":"core","pattern":"//core/...","languages":[],"quality_gate":{"rules":[]},"baseline":{"known": true, "findings_known": true, "violations_known": true,"findings_count":0,"violations_count":0}}]}`), "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.NotContains(t, text, "No baseline data found")
	assert.Contains(t, text, "0 findings accepted")
	assert.Contains(t, text, "0 architecture violations accepted")
}

func baselineJSON(known, findingsKnown, violationsKnown bool, findings, violations int) string {
	return fmt.Sprintf(`{"projects":[{"name":"core","pattern":"//core/...","languages":[],"quality_gate":{"rules":[]},"baseline":{"known":%t,"findings_known":%t,"violations_known":%t,"findings_count":%d,"violations_count":%d}}]}`, known, findingsKnown, violationsKnown, findings, violations)
}

func TestReadBaseline_WithAServerDoesNotAdviseJudgingToWriteALocalBaseline(t *testing.T) {
	result, err := read(t, fakeCLI(t, `{"server":"https://gavel.example","projects":[{"name":"core","pattern":"//core/...","languages":[],"quality_gate":{"rules":[]},"baseline":{"known":false}}]}`), "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "No baseline data found in .gavel/baseline")
	assert.Contains(t, text, "a run with a server does not write it")
	assert.Contains(t, text, "the baseline is kept by the server https://gavel.example")
	assert.NotContains(t, text, "Run `gavel judge` to establish a baseline")
}

func TestReadBaseline_AKindTheBaselineNeverKnewIsNotZeroAccepted(t *testing.T) {
	result, err := read(t, fakeCLI(t, baselineJSON(true, true, false, 4, 0)), "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "4 findings accepted")
	assert.Contains(t, text, "the baseline does not know the architecture")
	assert.NotContains(t, text, "0 architecture violations accepted")
}

func TestReadBaseline_ABaselineThatOnlyKnowsTheCoverageSaysItKnowsNeitherFindingsNorArchitecture(t *testing.T) {
	result, err := read(t, fakeCLI(t, baselineJSON(true, false, false, 0, 0)), "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "the baseline does not know the findings")
	assert.Contains(t, text, "the baseline does not know the architecture")
	assert.NotContains(t, text, "accepted")
}

func TestReadBaseline_WithoutABaselineSaysSo(t *testing.T) {
	result, err := read(t, fakeCLI(t, `{"projects":[{"name":"core","pattern":"//core/...","languages":[],"quality_gate":{"rules":[]},"baseline":{"known":false,"findings_count":0,"violations_count":0}}]}`), "gavel://projects/core/baseline")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "No baseline data found")
}

const oneBaselineUnreadableJSON = `{"projects": [
	{"name": "core", "pattern": "//core/...", "languages": [], "quality_gate": {"rules": [{"subtype": "coverage"}]}, "baseline": {}, "baseline_error": "get baseline: db down"},
	{"name": "web", "pattern": "//web/...", "languages": [], "quality_gate": {"rules": []}, "baseline": {"known": true, "findings_known": true, "violations_known": true, "findings_count": 4, "violations_count": 1}}
]}`

func TestReadBaseline_OfAProjectWhoseBaselineCannotBeReadSaysWhy(t *testing.T) {
	cli := fakeCLIWithExitCode(t, oneBaselineUnreadableJSON, 1)

	result, err := read(t, cli, "gavel://projects/core/baseline")

	require.NoError(t, err)
	text := result.Contents[0].Text
	assert.Contains(t, text, "The baseline cannot be read: get baseline: db down")
	assert.NotContains(t, text, "No baseline data found")
}

func TestReadBaseline_OfAnotherProjectIsAnsweredWhenOneBaselineCannotBeRead(t *testing.T) {
	cli := fakeCLIWithExitCode(t, oneBaselineUnreadableJSON, 1)

	result, err := read(t, cli, "gavel://projects/web/baseline")

	require.NoError(t, err)
	assert.Contains(t, result.Contents[0].Text, "Findings fingerprints: 4")
}

func TestReadProjectsAndQualityGate_AreAnsweredWhenABaselineCannotBeRead(t *testing.T) {
	cli := fakeCLIWithExitCode(t, oneBaselineUnreadableJSON, 1)

	projects, err := read(t, cli, "gavel://projects")
	require.NoError(t, err)
	assert.Contains(t, projects.Contents[0].Text, "## core")
	assert.Contains(t, projects.Contents[0].Text, "## web")

	gate, err := read(t, cli, "gavel://projects/core/quality-gate")
	require.NoError(t, err)
	assert.Contains(t, gate.Contents[0].Text, "coverage")
}
