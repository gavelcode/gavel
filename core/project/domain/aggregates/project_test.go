package aggregates_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/project/projecttest"
	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	testTime   = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func newProject(t *testing.T, pattern string) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"), projecttest.TargetPattern(t, pattern))
	require.NoError(t, err)
	project.ClearEvents()
	return project
}

func scopeOf(t *testing.T, pattern string, excludes ...string) valueobjects.Scope {
	t.Helper()
	parsed := make([]valueobjects.TargetPattern, 0, len(excludes))
	for _, exclude := range excludes {
		parsed = append(parsed, projecttest.TargetPattern(t, exclude))
	}
	scope, err := valueobjects.NewScope(projecttest.TargetPattern(t, pattern), parsed)
	require.NoError(t, err)
	return scope
}

func mustBridge(t *testing.T, name string) valueobjects.Bridge {
	t.Helper()
	bridge, err := valueobjects.NewBridge(name, "//tools/lint:"+name+".bzl%"+name, "."+name+".sarif", nil)
	require.NoError(t, err)
	return bridge
}

func mustLanguage(t *testing.T, name string) language.Language {
	t.Helper()
	lang, err := language.NewLanguage(name)
	require.NoError(t, err)
	return lang
}

func toolingOf(t *testing.T, languages []language.Language, selection map[string][]string, bridges ...valueobjects.Bridge) valueobjects.Tooling {
	t.Helper()
	tooling, err := valueobjects.NewTooling(languages, selection, bridges)
	require.NoError(t, err)
	return tooling
}

func policyOf(t *testing.T, subtypes ...string) gatepolicy.Policy {
	t.Helper()
	rules := make([]gatepolicy.Rule, 0, len(subtypes))
	for _, subtype := range subtypes {
		rule, err := gatepolicy.NewRule(subtype, gatepolicy.StrategyZeroTolerance)
		require.NoError(t, err)
		rules = append(rules, rule)
	}
	policy, err := gatepolicy.NewPolicy(rules)
	require.NoError(t, err)
	return policy
}

func TestNewProject(t *testing.T) {
	validKey := projecttest.Key(t, "my-service")
	validName := projecttest.Name(t, "My Service")
	validPattern := projecttest.TargetPattern(t, "//my-service/...")

	tests := []struct {
		name      string
		tenantID  tenant.TenantID
		key       valueobjects.Key
		projName  valueobjects.Name
		pattern   valueobjects.TargetPattern
		expectErr bool
	}{
		{name: "valid project", tenantID: testTenant, key: validKey, projName: validName, pattern: validPattern},
		{name: "zero tenant rejected", tenantID: tenant.TenantID{}, key: validKey, projName: validName, pattern: validPattern, expectErr: true},
		{name: "zero key rejected", tenantID: testTenant, key: valueobjects.Key{}, projName: validName, pattern: validPattern, expectErr: true},
		{name: "zero name rejected", tenantID: testTenant, key: validKey, projName: valueobjects.Name{}, pattern: validPattern, expectErr: true},
		{name: "zero target pattern rejected", tenantID: testTenant, key: validKey, projName: validName, pattern: valueobjects.TargetPattern{}, expectErr: true},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			project, err := aggregates.NewProject(tcase.tenantID, tcase.key, tcase.projName, tcase.pattern)

			if tcase.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
				return
			}

			require.NoError(t, err)
			assert.True(t, testTenant.Equal(project.TenantID()))
			assert.Equal(t, "my-service", project.Key())
			assert.Equal(t, "My Service", project.Name())
			assert.Equal(t, "//my-service/...", project.TargetPattern())
			assert.Equal(t, "main", project.DefaultBranch())
			assert.Empty(t, project.ExcludePatterns())
			assert.Empty(t, project.Languages())
			assert.Empty(t, project.ToolSelection())
			assert.Empty(t, project.Bridges())
			assert.Equal(t, 0, project.Version())
			assert.Empty(t, project.Events())
		})
	}
}

func TestNewProjectGeneratesUniqueIDs(t *testing.T) {
	first := newProject(t, "//service-a/...")
	second := newProject(t, "//service-b/...")

	assert.False(t, first.ID().Equal(second.ID()))
}

func TestRetargetMovesTheAnalysedPartOfTheRepository(t *testing.T) {
	project := newProject(t, "//my-service/...")

	require.NoError(t, project.Retarget(projecttest.TargetPattern(t, "//my-service/viol2/..."), testTime))

	assert.Equal(t, "//my-service/viol2/...", project.TargetPattern())
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(aggregates.TargetPatternUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.Equal(t, aggregates.EventNameTargetPatternUpdated, evt.EventName())
}

func TestRetargetKeepsExcludesThatStillResolveWithin(t *testing.T) {
	project := newProject(t, "//core/...")
	require.NoError(t, project.Rescope(scopeOf(t, "//core/...", "//core/gen/..."), testTime))

	require.NoError(t, project.Retarget(projecttest.TargetPattern(t, "//core/..."), testTime))

	assert.Equal(t, []string{"//core/gen/..."}, project.ExcludePatterns())
}

func TestRetargetRejectsPatternThatLeavesAnExcludeOutside(t *testing.T) {
	project := newProject(t, "//core/...")
	require.NoError(t, project.Rescope(scopeOf(t, "//core/...", "//core/gen/..."), testTime))
	project.ClearEvents()

	err := project.Retarget(projecttest.TargetPattern(t, "//apps/..."), testTime)

	require.Error(t, err)
	assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Equal(t, "//core/...", project.TargetPattern())
	assert.Empty(t, project.Events(), "a rejected retarget records no event")
}

func TestRetargetRejectsZeroPattern(t *testing.T) {
	project := newProject(t, "//my-service/...")

	err := project.Retarget(valueobjects.TargetPattern{}, testTime)

	require.Error(t, err)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Equal(t, "//my-service/...", project.TargetPattern())
	assert.Empty(t, project.Events())
}

func TestRescopeReplacesPatternAndExcludes(t *testing.T) {
	project := newProject(t, "//core/...")

	require.NoError(t, project.Rescope(scopeOf(t, "//apps/...", "//apps/gen/..."), testTime))

	assert.Equal(t, "//apps/...", project.TargetPattern())
	assert.Equal(t, []string{"//apps/gen/..."}, project.ExcludePatterns())
	events := project.Events()
	require.Len(t, events, 1)
	assert.Equal(t, aggregates.EventNameScopeUpdated, events[0].EventName())
	assert.Equal(t, testTime, events[0].OccurredAt())
}

func TestExcludePatternsReturnsDefensiveCopy(t *testing.T) {
	project := newProject(t, "//core/...")
	require.NoError(t, project.Rescope(scopeOf(t, "//core/...", "//core/gen/..."), testTime))

	project.ExcludePatterns()[0] = "tampered"

	assert.Equal(t, []string{"//core/gen/..."}, project.ExcludePatterns())
}

func TestEquipReplacesTheToolingAsOne(t *testing.T) {
	project := newProject(t, "//my-service/...")
	tooling := toolingOf(t,
		[]language.Language{mustLanguage(t, "go")},
		map[string][]string{"go": {"golangci-lint", "archtest"}},
		mustBridge(t, "shellcheck"),
	)

	project.Equip(tooling, testTime)

	assert.Equal(t, []language.Language{mustLanguage(t, "go")}, project.Languages())
	assert.Equal(t, map[string][]string{"go": {"golangci-lint", "archtest"}}, project.ToolSelection())
	require.Len(t, project.Bridges(), 1)
	assert.Equal(t, "shellcheck", project.Bridges()[0].Name())
	events := project.Events()
	require.Len(t, events, 1, "one event for the whole tooling")
	assert.Equal(t, aggregates.EventNameToolingUpdated, events[0].EventName())
	assert.Equal(t, testTime, events[0].OccurredAt())
}

func TestToolSelectionAndBridgesReturnDefensiveCopies(t *testing.T) {
	project := newProject(t, "//my-service/...")
	project.Equip(toolingOf(t, nil, map[string][]string{"go": {"golangci-lint"}}, mustBridge(t, "shellcheck")), testTime)

	mutated := project.ToolSelection()
	mutated["go"][0] = "tampered"
	mutated["java"] = []string{"pmd"}
	project.Bridges()[0] = mustBridge(t, "tampered")

	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, project.ToolSelection())
	assert.Equal(t, "shellcheck", project.Bridges()[0].Name())
}

func TestAdoptLanguagesKeepsSelectionAndBridges(t *testing.T) {
	project := newProject(t, "//my-service/...")
	project.Equip(toolingOf(t, []language.Language{mustLanguage(t, "go")}, map[string][]string{"go": {"golangci-lint"}}, mustBridge(t, "shellcheck")), testTime)
	project.ClearEvents()

	project.AdoptLanguages([]language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)

	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
	assert.Equal(t, map[string][]string{"go": {"golangci-lint"}}, project.ToolSelection())
	require.Len(t, project.Bridges(), 1)
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(aggregates.LanguagesUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestAdoptLanguagesCopiesTheInputAndTheOutput(t *testing.T) {
	project := newProject(t, "//my-service/...")
	input := []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}
	project.AdoptLanguages(input, testTime)

	input[0] = mustLanguage(t, "rust")
	project.Languages()[1] = mustLanguage(t, "rust")

	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
}

func TestAdoptLanguagesReportsWhetherTheSetChanged(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed := project.AdoptLanguages([]language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)

	assert.True(t, changed)
	assert.Len(t, project.Events(), 1)
}

func TestAdoptLanguagesIsANoOpForTheSameSet(t *testing.T) {
	project := newProject(t, "//my-service/...")
	project.AdoptLanguages([]language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)
	project.ClearEvents()

	changed := project.AdoptLanguages([]language.Language{mustLanguage(t, "go"), mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)

	assert.False(t, changed)
	assert.Empty(t, project.Events())
	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
}

func TestAdoptLanguagesIsANoOpForNoneWhenNoneAreSet(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed := project.AdoptLanguages(nil, testTime)

	assert.False(t, changed)
	assert.Empty(t, project.Events())
}

func TestEnforceGateAdoptsANewPolicy(t *testing.T) {
	project := newProject(t, "//my-service/...")
	policy := policyOf(t, "code_quality")

	changed := project.EnforceGate(policy, testTime)

	assert.True(t, changed)
	assert.True(t, policy.Equal(project.GatePolicy()))
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(aggregates.QualityGateUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestEnforceGateIsANoOpForThePolicyAlreadyInForce(t *testing.T) {
	project := newProject(t, "//my-service/...")
	project.EnforceGate(policyOf(t, "code_quality", "sast"), testTime)
	project.ClearEvents()

	changed := project.EnforceGate(policyOf(t, "sast", "code_quality"), testTime)

	assert.False(t, changed)
	assert.Empty(t, project.Events())
}

func TestEnforceGateReplacesADifferentPolicy(t *testing.T) {
	project := newProject(t, "//my-service/...")
	project.EnforceGate(policyOf(t, "code_quality"), testTime)
	project.ClearEvents()

	changed := project.EnforceGate(gatepolicy.Policy{}, testTime)

	assert.True(t, changed)
	assert.Empty(t, project.GatePolicy().Rules())
	assert.Len(t, project.Events(), 1)
}

func TestEnforceArchitectureAdoptsThePolicy(t *testing.T) {
	project := newProject(t, "//my-service/...")
	require.Nil(t, project.Policy())
	layer, err := archpolicy.NewLayer("domain", []string{"//core/domain/..."})
	require.NoError(t, err)
	policy, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, true)
	require.NoError(t, err)

	project.EnforceArchitecture(policy, testTime)

	require.NotNil(t, project.Policy())
	assert.Len(t, project.Policy().Layers(), 1)
	events := project.Events()
	require.Len(t, events, 1)
	assert.Equal(t, aggregates.EventNameArchitecturePolicyUpdated, events[0].EventName())
}

func TestReconstituteProjectRestoresEveryField(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	scope := scopeOf(t, "//my-service/...", "//my-service/gen/...")
	tooling := toolingOf(t,
		[]language.Language{mustLanguage(t, "java")},
		map[string][]string{"java": {"pmd"}},
		mustBridge(t, "shellcheck"),
	)
	gate := policyOf(t, "code_quality")
	layer, err := archpolicy.NewLayer("domain", []string{"//core/domain/..."})
	require.NoError(t, err)
	architecture, err := archpolicy.NewPolicy([]archpolicy.Layer{layer}, nil, false)
	require.NoError(t, err)

	project, err := aggregates.ReconstituteProject(projectID, testTenant, "my-service", "My Service", "develop", scope, tooling, gate, &architecture, 4)

	require.NoError(t, err)
	assert.True(t, projectID.Equal(project.ID()))
	assert.True(t, testTenant.Equal(project.TenantID()))
	assert.Equal(t, "my-service", project.Key())
	assert.Equal(t, "My Service", project.Name())
	assert.Equal(t, "//my-service/...", project.TargetPattern())
	assert.Equal(t, []string{"//my-service/gen/..."}, project.ExcludePatterns())
	assert.Equal(t, "develop", project.DefaultBranch())
	assert.Equal(t, []language.Language{mustLanguage(t, "java")}, project.Languages())
	assert.Equal(t, map[string][]string{"java": {"pmd"}}, project.ToolSelection())
	require.Len(t, project.Bridges(), 1)
	assert.Equal(t, "shellcheck", project.Bridges()[0].Name())
	assert.True(t, gate.Equal(project.GatePolicy()))
	require.NotNil(t, project.Policy())
	assert.Len(t, project.Policy().Layers(), 1)
	assert.Equal(t, 4, project.Version())
	assert.Empty(t, project.Events())
}

func TestReconstituteProjectRefusesAZeroIdAndAZeroTenant(t *testing.T) {
	scope := scopeOf(t, "//a/...")

	_, err := aggregates.ReconstituteProject(valueobjects.ProjectID{}, testTenant, "k", "n", "main", scope, valueobjects.Tooling{}, gatepolicy.Policy{}, nil, 1)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)

	_, err = aggregates.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), tenant.TenantID{}, "k", "n", "main", scope, valueobjects.Tooling{}, gatepolicy.Policy{}, nil, 1)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestReconstituteProjectRejectsWhatAStoredProjectCannotBe(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	scope := scopeOf(t, "//a/...")
	tests := []struct {
		name    string
		tenant  tenant.TenantID
		key     string
		pname   string
		branch  string
		scope   valueobjects.Scope
		version int
	}{
		{name: "bad key", tenant: testTenant, key: "Bad Key", pname: "n", branch: "main", scope: scope, version: 1},
		{name: "empty name", tenant: testTenant, key: "k", pname: " ", branch: "main", scope: scope, version: 1},
		{name: "empty branch", tenant: testTenant, key: "k", pname: "n", branch: "", scope: scope, version: 1},
		{name: "blank branch", tenant: testTenant, key: "k", pname: "n", branch: "   ", scope: scope, version: 1},
		{name: "zero scope", tenant: testTenant, key: "k", pname: "n", branch: "main", scope: valueobjects.Scope{}, version: 1},
		{name: "version zero", tenant: testTenant, key: "k", pname: "n", branch: "main", scope: scope, version: 0},
		{name: "negative version", tenant: testTenant, key: "k", pname: "n", branch: "main", scope: scope, version: -1},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := aggregates.ReconstituteProject(projectID, tcase.tenant, tcase.key, tcase.pname, tcase.branch, tcase.scope, valueobjects.Tooling{}, gatepolicy.Policy{}, nil, tcase.version)

			require.Error(t, err)
			assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
		})
	}
}

func TestRescopeRejectsZeroScope(t *testing.T) {
	project := newProject(t, "//core/...")

	err := project.Rescope(valueobjects.Scope{}, testTime)

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Equal(t, "//core/...", project.TargetPattern())
	assert.Empty(t, project.Events(), "a rejected rescope records no event")
}

func mustBranch(t *testing.T, name string) valueobjects.Branch {
	t.Helper()
	branch, err := valueobjects.NewBranch(name)
	require.NoError(t, err)
	return branch
}

func TestFollowDefaultBranchAdoptsAnotherBranch(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed, err := project.FollowDefaultBranch(mustBranch(t, "develop"), testTime)

	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, "develop", project.DefaultBranch())
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(aggregates.DefaultBranchChanged)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestFollowDefaultBranchIsANoOpForTheBranchAlreadyFollowed(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed, err := project.FollowDefaultBranch(mustBranch(t, "main"), testTime)

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, "main", project.DefaultBranch())
	assert.Empty(t, project.Events())
}

func TestFollowDefaultBranchRejectsAZeroBranch(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed, err := project.FollowDefaultBranch(valueobjects.Branch{}, testTime)

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.False(t, changed)
	assert.Equal(t, "main", project.DefaultBranch())
	assert.Empty(t, project.Events())
}

func TestAdoptInitialGateSetsTheGateOfAProjectWithNone(t *testing.T) {
	project := newProject(t, "//my-service/...")
	policy := policyOf(t, "code_quality")

	err := project.AdoptInitialGate(policy, testTime)

	require.NoError(t, err)
	assert.True(t, policy.Equal(project.GatePolicy()))
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(aggregates.QualityGateUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestAdoptInitialGateRefusesAProjectThatHasRules(t *testing.T) {
	project := newProject(t, "//my-service/...")
	project.EnforceGate(policyOf(t, "code_quality"), testTime)
	project.ClearEvents()

	err := project.AdoptInitialGate(policyOf(t, "sast"), testTime)

	require.ErrorIs(t, err, aggregates.ErrGateAlreadySet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.True(t, policyOf(t, "code_quality").Equal(project.GatePolicy()))
	assert.Empty(t, project.Events())
}

func TestAdoptInitialGateAcceptsAnEmptyPolicyWithoutAnEvent(t *testing.T) {
	project := newProject(t, "//my-service/...")

	err := project.AdoptInitialGate(gatepolicy.Policy{}, testTime)

	require.NoError(t, err)
	assert.Empty(t, project.GatePolicy().Rules())
	assert.Empty(t, project.Events())
}
