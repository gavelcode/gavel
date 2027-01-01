package project_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var (
	testTime   = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func newProject(t *testing.T, pattern string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"), projecttest.TargetPattern(t, pattern), projecttest.Moment)
	require.NoError(t, err)
	project.ClearEvents()
	return project
}

func enforceGate(t *testing.T, project *projectagg.Project, policy gatepolicy.Policy, at time.Time) bool {
	t.Helper()
	changed, err := project.EnforceGate(policy, at)
	require.NoError(t, err)
	return changed
}

func adoptLanguages(t *testing.T, project *projectagg.Project, languages []language.Language, at time.Time) bool {
	t.Helper()
	changed, err := project.AdoptLanguages(languages, at)
	require.NoError(t, err)
	return changed
}

func mustLanguage(t *testing.T, name string) language.Language {
	t.Helper()
	lang, err := language.NewLanguage(name)
	require.NoError(t, err)
	return lang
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
			project, err := projectagg.NewProject(tcase.tenantID, tcase.key, tcase.projName, tcase.pattern, projecttest.Moment)

			if tcase.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
				return
			}

			require.NoError(t, err)
			assert.True(t, testTenant.Equal(project.TenantID()))
			assert.Equal(t, "my-service", project.Key().String())
			assert.Equal(t, "My Service", project.Name().String())
			assert.Equal(t, "//my-service/...", project.Pattern().String())
			assert.Equal(t, "main", project.DefaultBranch().String())
			assert.Empty(t, project.Languages())
			assert.Equal(t, 0, project.Version())
			require.Len(t, project.Events(), 1)
			assert.Equal(t, projectagg.EventNameRegistered, project.Events()[0].EventName())
		})
	}
}

func TestNewProjectCanBeBornFollowingAnotherBranch(t *testing.T) {
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"),
		projecttest.TargetPattern(t, "//my-service/..."), projecttest.Moment, projectagg.FollowingBranch(mustBranch(t, "develop")))

	require.NoError(t, err)
	assert.Equal(t, "develop", project.DefaultBranch().String())
	require.Len(t, project.Events(), 1, "the branch a project is born with is not a change of its own")
	assert.Equal(t, projectagg.EventNameRegistered, project.Events()[0].EventName())
}

func TestNewProjectAlwaysRecordsItsRegistration(t *testing.T) {
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"),
		projecttest.TargetPattern(t, "//my-service/..."), testTime)

	require.NoError(t, err)
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(projectagg.Registered)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
	assert.True(t, testTenant.Equal(evt.TenantID()))
	assert.Equal(t, "my-service", evt.Key().String())
	assert.Equal(t, testTime, evt.OccurredAt())
}

func TestNewProjectRejectsARegistrationWithoutAMoment(t *testing.T) {
	_, err := projectagg.NewProject(testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"),
		projecttest.TargetPattern(t, "//my-service/..."), time.Time{})

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestNewProjectRejectsABirthBranchThatIsZero(t *testing.T) {
	_, err := projectagg.NewProject(testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"),
		projecttest.TargetPattern(t, "//my-service/..."), projecttest.Moment, projectagg.FollowingBranch(valueobjects.Branch{}))

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestNewProjectGeneratesUniqueIDs(t *testing.T) {
	first := newProject(t, "//service-a/...")
	second := newProject(t, "//service-b/...")

	assert.False(t, first.ID().Equal(second.ID()))
}

func TestAdoptLanguagesReplacesTheLanguages(t *testing.T) {
	project := newProject(t, "//my-service/...")
	adoptLanguages(t, &project, []language.Language{mustLanguage(t, "go")}, testTime)
	project.ClearEvents()

	adoptLanguages(t, &project, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)

	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(projectagg.LanguagesUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestAdoptLanguagesKeepsTheFirstAppearanceOfARepeatedLanguage(t *testing.T) {
	project := newProject(t, "//my-service/...")

	adoptLanguages(t, &project, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go"), mustLanguage(t, "JAVA")}, testTime)

	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
}

func TestAdoptLanguagesCopiesTheInputAndTheOutput(t *testing.T) {
	project := newProject(t, "//my-service/...")
	input := []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}
	adoptLanguages(t, &project, input, testTime)

	input[0] = mustLanguage(t, "rust")
	project.Languages()[1] = mustLanguage(t, "rust")

	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
}

func TestAdoptLanguagesReportsWhetherTheSetChanged(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed := adoptLanguages(t, &project, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)

	assert.True(t, changed)
	assert.Len(t, project.Events(), 1)
}

func TestAdoptLanguagesIsANoOpForTheSameSet(t *testing.T) {
	project := newProject(t, "//my-service/...")
	adoptLanguages(t, &project, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)
	project.ClearEvents()

	changed := adoptLanguages(t, &project, []language.Language{mustLanguage(t, "go"), mustLanguage(t, "java"), mustLanguage(t, "go")}, testTime)

	assert.False(t, changed)
	assert.Empty(t, project.Events())
	assert.Equal(t, []language.Language{mustLanguage(t, "java"), mustLanguage(t, "go")}, project.Languages())
}

func TestAdoptLanguagesIsANoOpForNoneWhenNoneAreSet(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed := adoptLanguages(t, &project, nil, testTime)

	assert.False(t, changed)
	assert.Empty(t, project.Events())
}

func TestEnforceGateAdoptsANewPolicy(t *testing.T) {
	project := newProject(t, "//my-service/...")
	policy := policyOf(t, "code_quality")

	changed := enforceGate(t, &project, policy, testTime)

	assert.True(t, changed)
	assert.True(t, policy.Equal(project.GatePolicy()))
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(projectagg.QualityGateUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestEnforceGateIsANoOpForThePolicyAlreadyInForce(t *testing.T) {
	project := newProject(t, "//my-service/...")
	enforceGate(t, &project, policyOf(t, "code_quality", "sast"), testTime)
	project.ClearEvents()

	changed := enforceGate(t, &project, policyOf(t, "sast", "code_quality"), testTime)

	assert.False(t, changed)
	assert.Empty(t, project.Events())
}

func TestEnforceGateReplacesADifferentPolicy(t *testing.T) {
	project := newProject(t, "//my-service/...")
	enforceGate(t, &project, policyOf(t, "code_quality"), testTime)
	project.ClearEvents()

	changed := enforceGate(t, &project, gatepolicy.Policy{}, testTime)

	assert.True(t, changed)
	assert.Empty(t, project.GatePolicy().Rules())
	assert.Len(t, project.Events(), 1)
}

func TestReconstituteProjectRestoresEveryField(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	gate := policyOf(t, "code_quality")

	project, err := projectagg.ReconstituteProject(projectID, testTenant, projecttest.Key(t, "my-service"), projecttest.Name(t, "My Service"), mustBranch(t, "develop"),
		projecttest.TargetPattern(t, "//my-service/..."), []language.Language{mustLanguage(t, "java")}, gate, true, nil, 4)

	require.NoError(t, err)
	assert.True(t, projectID.Equal(project.ID()))
	assert.True(t, testTenant.Equal(project.TenantID()))
	assert.Equal(t, projecttest.Key(t, "my-service"), project.Key())
	assert.Equal(t, projecttest.Name(t, "My Service"), project.Name())
	assert.Equal(t, "//my-service/...", project.Pattern().String())
	assert.Equal(t, mustBranch(t, "develop"), project.DefaultBranch())
	assert.Equal(t, []language.Language{mustLanguage(t, "java")}, project.Languages())
	assert.True(t, gate.Equal(project.GatePolicy()))
	assert.True(t, project.GateDecided())
	assert.Equal(t, 4, project.Version())
	assert.Empty(t, project.Events())
}

func TestReconstituteProjectKeepsTheLanguagesDistinct(t *testing.T) {
	project, err := projectagg.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), testTenant, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "main"),
		projecttest.TargetPattern(t, "//a/..."), []language.Language{mustLanguage(t, "go"), mustLanguage(t, "Go")}, gatepolicy.Policy{}, false, nil, 1)

	require.NoError(t, err)
	assert.Equal(t, []language.Language{mustLanguage(t, "go")}, project.Languages())
}

func TestReconstituteProjectRefusesAZeroIdAndAZeroTenant(t *testing.T) {
	pattern := projecttest.TargetPattern(t, "//a/...")

	_, err := projectagg.ReconstituteProject(valueobjects.ProjectID{}, testTenant, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "main"), pattern, nil, gatepolicy.Policy{}, false, nil, 1)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)

	_, err = projectagg.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), tenant.TenantID{}, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "main"), pattern, nil, gatepolicy.Policy{}, false, nil, 1)
	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestReconstituteProjectRejectsWhatAStoredProjectCannotBe(t *testing.T) {
	projectID := valueobjects.NewProjectID(uuid.New())
	key, name, branch := projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "main")
	pattern := projecttest.TargetPattern(t, "//a/...")
	tests := []struct {
		name    string
		key     valueobjects.Key
		pname   valueobjects.Name
		branch  valueobjects.Branch
		pattern valueobjects.TargetPattern
		version int
	}{
		{name: "zero key", key: valueobjects.Key{}, pname: name, branch: branch, pattern: pattern, version: 1},
		{name: "zero name", key: key, pname: valueobjects.Name{}, branch: branch, pattern: pattern, version: 1},
		{name: "zero branch", key: key, pname: name, branch: valueobjects.Branch{}, pattern: pattern, version: 1},
		{name: "zero target pattern", key: key, pname: name, branch: branch, pattern: valueobjects.TargetPattern{}, version: 1},
		{name: "version zero", key: key, pname: name, branch: branch, pattern: pattern, version: 0},
		{name: "negative version", key: key, pname: name, branch: branch, pattern: pattern, version: -1},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := projectagg.ReconstituteProject(projectID, testTenant, tcase.key, tcase.pname, tcase.branch, tcase.pattern, nil, gatepolicy.Policy{}, false, nil, tcase.version)

			require.Error(t, err)
			assert.ErrorIs(t, err, valueobjects.ErrInvalidProject)
		})
	}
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
	assert.Equal(t, "develop", project.DefaultBranch().String())
	events := project.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(projectagg.DefaultBranchChanged)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestFollowDefaultBranchIsANoOpForTheBranchAlreadyFollowed(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed, err := project.FollowDefaultBranch(mustBranch(t, "main"), testTime)

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, "main", project.DefaultBranch().String())
	assert.Empty(t, project.Events())
}

func TestFollowDefaultBranchRejectsAZeroBranch(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed, err := project.FollowDefaultBranch(valueobjects.Branch{}, testTime)

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.False(t, changed)
	assert.Equal(t, "main", project.DefaultBranch().String())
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
	evt, ok := events[0].(projectagg.QualityGateUpdated)
	require.True(t, ok)
	assert.True(t, project.ID().Equal(evt.ProjectID()))
}

func TestAdoptInitialGateRefusesAProjectThatHasRules(t *testing.T) {
	project := newProject(t, "//my-service/...")
	enforceGate(t, &project, policyOf(t, "code_quality"), testTime)
	project.ClearEvents()

	err := project.AdoptInitialGate(policyOf(t, "sast"), testTime)

	require.ErrorIs(t, err, projectagg.ErrGateAlreadySet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.True(t, policyOf(t, "code_quality").Equal(project.GatePolicy()))
	assert.Empty(t, project.Events())
}

func TestAdoptInitialGateRefusesAPolicyWithoutRules(t *testing.T) {
	project := newProject(t, "//my-service/...")

	err := project.AdoptInitialGate(gatepolicy.Policy{}, testTime)

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.Contains(t, err.Error(), "an initial gate needs at least one rule")
	assert.Empty(t, project.GatePolicy().Rules())
	assert.Empty(t, project.Events())
}

func TestAdoptLanguagesRefusesAZeroLanguage(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed, err := project.AdoptLanguages([]language.Language{mustLanguage(t, "go"), {}}, testTime)

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
	assert.Equal(t, failure.Validation, failure.Of(err))
	assert.False(t, changed)
	assert.Empty(t, project.Languages())
	assert.Empty(t, project.Events())
}

func branchNames(branches []valueobjects.Branch) []string {
	names := make([]string, 0, len(branches))
	for _, branch := range branches {
		names = append(names, branch.String())
	}
	return names
}

func follow(t *testing.T, project *projectagg.Project, name string) {
	t.Helper()
	_, err := project.FollowDefaultBranch(mustBranch(t, name), testTime)
	require.NoError(t, err)
}

func TestANewProjectHasFollowedNoOtherBranch(t *testing.T) {
	project := newProject(t, "//my-service/...")

	assert.Empty(t, project.FormerDefaultBranches())
}

func TestFollowDefaultBranchRemembersTheBranchItLeaves(t *testing.T) {
	project := newProject(t, "//my-service/...")

	follow(t, &project, "trunk")

	assert.Equal(t, []string{"main"}, branchNames(project.FormerDefaultBranches()))
}

func TestFollowDefaultBranchPutsTheLastBranchLeftFirst(t *testing.T) {
	project := newProject(t, "//my-service/...")

	follow(t, &project, "trunk")
	follow(t, &project, "dev")
	follow(t, &project, "release")

	assert.Equal(t, "release", project.DefaultBranch().String())
	assert.Equal(t, []string{"dev", "trunk", "main"}, branchNames(project.FormerDefaultBranches()))
}

func TestFollowDefaultBranchTakesTheNewBranchOutOfTheFormerOnes(t *testing.T) {
	project := newProject(t, "//my-service/...")
	follow(t, &project, "trunk")
	follow(t, &project, "dev")

	follow(t, &project, "main")

	assert.Equal(t, "main", project.DefaultBranch().String())
	assert.Equal(t, []string{"dev", "trunk"}, branchNames(project.FormerDefaultBranches()))
}

func TestFollowDefaultBranchListsEachBranchOnce(t *testing.T) {
	project := newProject(t, "//my-service/...")

	follow(t, &project, "trunk")
	follow(t, &project, "main")
	follow(t, &project, "trunk")
	follow(t, &project, "main")

	assert.Equal(t, []string{"trunk"}, branchNames(project.FormerDefaultBranches()))
}

func TestFollowingTheSameBranchAgainChangesNoFormerBranch(t *testing.T) {
	project := newProject(t, "//my-service/...")
	follow(t, &project, "trunk")

	changed, err := project.FollowDefaultBranch(mustBranch(t, "trunk"), testTime)

	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, []string{"main"}, branchNames(project.FormerDefaultBranches()))
}

func TestFormerDefaultBranchesAreACopy(t *testing.T) {
	project := newProject(t, "//my-service/...")
	follow(t, &project, "trunk")

	project.FormerDefaultBranches()[0] = mustBranch(t, "tampered")

	assert.Equal(t, []string{"main"}, branchNames(project.FormerDefaultBranches()))
}

func TestReconstituteProjectRestoresTheFormerBranchesAsACopy(t *testing.T) {
	former := []valueobjects.Branch{mustBranch(t, "dev"), mustBranch(t, "main")}

	project, err := projectagg.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), testTenant, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "trunk"),
		projecttest.TargetPattern(t, "//a/..."), nil, gatepolicy.Policy{}, false, former, 2)
	former[0] = mustBranch(t, "tampered")

	require.NoError(t, err)
	assert.Equal(t, []string{"dev", "main"}, branchNames(project.FormerDefaultBranches()))
}

func TestReconstituteProjectRejectsFormerBranchesThatCannotBeStored(t *testing.T) {
	tests := []struct {
		name   string
		former []valueobjects.Branch
	}{
		{name: "a zero branch", former: []valueobjects.Branch{{}}},
		{name: "the current branch", former: []valueobjects.Branch{mustBranch(t, "trunk")}},
		{name: "a branch twice", former: []valueobjects.Branch{mustBranch(t, "dev"), mustBranch(t, "dev")}},
	}
	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			_, err := projectagg.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), testTenant, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "trunk"),
				projecttest.TargetPattern(t, "//a/..."), nil, gatepolicy.Policy{}, false, tcase.former, 2)

			require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
		})
	}
}

func TestAProjectStartsWithItsGateUndecided(t *testing.T) {
	project := newProject(t, "//my-service/...")

	assert.False(t, project.GateDecided())
}

func TestAnEmptyGateEnforcedOnPurposeIsADecision(t *testing.T) {
	project := newProject(t, "//my-service/...")

	changed := enforceGate(t, &project, gatepolicy.Policy{}, testTime)

	assert.True(t, changed, "the decision has to be stored")
	assert.True(t, project.GateDecided())
	assert.Empty(t, project.GatePolicy().Rules())
	assert.Empty(t, project.Events(), "the rules did not change")
	assert.False(t, enforceGate(t, &project, gatepolicy.Policy{}, testTime), "deciding twice changes nothing")
}

func TestAGateThatWasEmptiedCannotBeAdoptedAgain(t *testing.T) {
	project := newProject(t, "//my-service/...")
	require.NoError(t, project.AdoptInitialGate(policyOf(t, "code_quality"), testTime))
	enforceGate(t, &project, gatepolicy.Policy{}, testTime)
	project.ClearEvents()

	err := project.AdoptInitialGate(policyOf(t, "sast"), testTime)

	require.ErrorIs(t, err, projectagg.ErrGateAlreadySet)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.Empty(t, project.GatePolicy().Rules())
	assert.Empty(t, project.Events())
}

func TestAdoptingTheInitialGateDecidesIt(t *testing.T) {
	project := newProject(t, "//my-service/...")

	require.NoError(t, project.AdoptInitialGate(policyOf(t, "code_quality"), testTime))

	assert.True(t, project.GateDecided())
}

func TestAProjectReconstitutedWithItsGateDecidedRefusesAnInitialGate(t *testing.T) {
	project, err := projectagg.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), testTenant, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "main"),
		projecttest.TargetPattern(t, "//a/..."), nil, gatepolicy.Policy{}, true, nil, 3)
	require.NoError(t, err)

	err = project.AdoptInitialGate(policyOf(t, "code_quality"), testTime)

	require.ErrorIs(t, err, projectagg.ErrGateAlreadySet)
}

func TestAProjectRefusesAnActWithoutAMoment(t *testing.T) {
	other := mustBranch(t, "trunk")
	tests := map[string]func(project *projectagg.Project) error{
		"adopting other languages": func(project *projectagg.Project) error {
			_, err := project.AdoptLanguages([]language.Language{mustLanguage(t, "go")}, time.Time{})
			return fmt.Errorf("act: %w", err)
		},
		"adopting no languages": func(project *projectagg.Project) error {
			_, err := project.AdoptLanguages(nil, time.Time{})
			return fmt.Errorf("act: %w", err)
		},
		"enforcing a gate": func(project *projectagg.Project) error {
			_, err := project.EnforceGate(policyOf(t, "code_quality"), time.Time{})
			return fmt.Errorf("act: %w", err)
		},
		"adopting the initial gate": func(project *projectagg.Project) error {
			return project.AdoptInitialGate(policyOf(t, "code_quality"), time.Time{})
		},
		"following another branch": func(project *projectagg.Project) error {
			_, err := project.FollowDefaultBranch(other, time.Time{})
			return fmt.Errorf("act: %w", err)
		},
	}
	for name, act := range tests {
		t.Run(name, func(t *testing.T) {
			project := newProject(t, "//my-service/...")

			err := act(&project)

			require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
			assert.Equal(t, failure.Validation, failure.Of(err))
			assert.Empty(t, project.Events())
			assert.Empty(t, project.Languages())
			assert.Empty(t, project.GatePolicy().Rules())
			assert.False(t, project.GateDecided())
			assert.Equal(t, "main", project.DefaultBranch().String())
		})
	}
}

func TestReconstituteProjectRefusesAnEmptyLanguage(t *testing.T) {
	_, err := projectagg.ReconstituteProject(valueobjects.NewProjectID(uuid.New()), testTenant, projecttest.Key(t, "k"), projecttest.Name(t, "n"), mustBranch(t, "main"),
		projecttest.TargetPattern(t, "//..."), []language.Language{mustLanguage(t, "go"), {}}, gatepolicy.Policy{}, false, nil, 1)

	require.ErrorIs(t, err, valueobjects.ErrInvalidProject)
}

func TestAPartDiffersFromAnEarlierStateOnlyWhenThatPartChanged(t *testing.T) {
	earlier := newProject(t, "//my-service/...")
	later := earlier
	enforceGate(t, &later, policyOf(t, "code_quality"), testTime)

	assert.True(t, later.PartDiffersFrom(earlier, projectagg.PartQualityGate))
	assert.False(t, later.PartDiffersFrom(earlier, projectagg.PartLanguages))
	assert.False(t, later.PartDiffersFrom(earlier, projectagg.PartDefaultBranch))

	adoptLanguages(t, &later, []language.Language{mustLanguage(t, "go")}, testTime)
	branch, err := valueobjects.NewBranch("develop")
	require.NoError(t, err)
	_, err = later.FollowDefaultBranch(branch, testTime)
	require.NoError(t, err)

	assert.True(t, later.PartDiffersFrom(earlier, projectagg.PartLanguages))
	assert.True(t, later.PartDiffersFrom(earlier, projectagg.PartDefaultBranch))
	assert.False(t, later.PartDiffersFrom(later, projectagg.PartQualityGate))
}

func TestADecidedEmptyGateIsNotTheGateThatWasNeverDecided(t *testing.T) {
	earlier := newProject(t, "//my-service/...")
	later := earlier
	enforceGate(t, &later, gatepolicy.Policy{}, testTime)

	assert.True(t, later.PartDiffersFrom(earlier, projectagg.PartQualityGate))
}
