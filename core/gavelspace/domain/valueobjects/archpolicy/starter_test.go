package archpolicy_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
)

func layerNames(policy archpolicy.Policy) []string {
	names := make([]string, 0, len(policy.Layers()))
	for _, layer := range policy.Layers() {
		names = append(names, layer.Name())
	}
	return names
}

func patternsOf(t *testing.T, policy archpolicy.Policy, name string) []string {
	t.Helper()
	for _, layer := range policy.Layers() {
		if layer.Name() == name {
			return layer.Patterns()
		}
	}
	require.Failf(t, "layer not found", "%s", name)
	return nil
}

func TestNewStarter_ALanguageWithItsFourLayersGetsTheUsualPolicy(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"go"}, folders(
		"internal/domain/order", "internal/application", "internal/infrastructure/db", "internal/userinterface/http"))

	require.True(t, ok)
	policy := starter.Policy()
	assert.Equal(t, []string{"domain", "application", "infrastructure", "userinterface"}, layerNames(policy))
	assert.Equal(t, []string{"internal/domain/..."}, patternsOf(t, policy, "domain"))
	assert.True(t, policy.DetectCycles())
	rules := policy.DenyRules()
	require.Len(t, rules, 4)
	assert.Equal(t, "domain-imports-nothing", rules[0].Name())
	assert.Equal(t, "domain", rules[0].Source())
	assert.Equal(t, []string{"application", "infrastructure", "userinterface"}, rules[0].Deny())
	assert.Equal(t, "application-imports-domain-only", rules[1].Name())
	assert.Equal(t, []string{"infrastructure", "userinterface"}, rules[1].Deny())
	assert.Equal(t, "infrastructure-no-application", rules[2].Name())
	assert.Equal(t, []string{"application", "userinterface"}, rules[2].Deny())
	assert.Equal(t, "userinterface-application-only", rules[3].Name())
	assert.Equal(t, []string{"domain", "infrastructure"}, rules[3].Deny())
	assert.True(t, starter.Covers("go"))
}

func TestNewStarter_ALanguageWithOneLayerAloneIsNotCovered(t *testing.T) {
	_, ok := archpolicy.NewStarter([]string{"go"}, folders("internal/domain/order", "cmd/app"))

	assert.False(t, ok)
}

func TestNewStarter_NoFoldersCoverNothing(t *testing.T) {
	_, ok := archpolicy.NewStarter([]string{"go", "java"}, folders())

	assert.False(t, ok)
}

func TestNewStarter_ALanguageWithoutConventionIsNotCovered(t *testing.T) {
	_, ok := archpolicy.NewStarter([]string{"cobol", "common"}, folders("internal/domain", "internal/application"))

	assert.False(t, ok)
}

func TestNewStarter_OnlyTheLayersThatExistRemainWithTheirRules(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"go"}, folders("internal/domain", "internal/application"))

	require.True(t, ok)
	policy := starter.Policy()
	assert.Equal(t, []string{"domain", "application"}, layerNames(policy))
	rules := policy.DenyRules()
	require.Len(t, rules, 1)
	assert.Equal(t, "domain-imports-nothing", rules[0].Name())
	assert.Equal(t, []string{"application"}, rules[0].Deny())
}

func TestNewStarter_OnlyThePatternsOfTheLanguagesThatClaimAFolderAreProposed(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"go", "typescript", "python"}, folders(
		"internal/domain", "internal/application", "src/domain", "src/application", "src/infrastructure"))

	require.True(t, ok)
	policy := starter.Policy()
	assert.Equal(t, []string{"internal/domain/...", "src/domain/..."}, patternsOf(t, policy, "domain"))
	assert.Equal(t, []string{"internal/application/...", "src/application/..."}, patternsOf(t, policy, "application"))
	assert.Equal(t, []string{"src/infrastructure/..."}, patternsOf(t, policy, "infrastructure"))
	assert.NotContains(t, layerNames(policy), "userinterface")
	assert.True(t, starter.Covers("go"))
	assert.True(t, starter.Covers("typescript"))
	assert.True(t, starter.Covers("python"))
}

func TestNewStarter_ALanguageThatClaimsOnlyOneLayerDoesNotContributeItsPattern(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"go", "typescript"}, folders(
		"internal/domain", "internal/application", "internal/infrastructure", "src/userinterface"))

	require.True(t, ok)
	policy := starter.Policy()
	assert.NotContains(t, layerNames(policy), "userinterface")
	assert.True(t, starter.Covers("go"))
	assert.False(t, starter.Covers("typescript"))
}

func TestNewStarter_JavaLayersAreClaimedThroughThePackage(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"java"}, folders(
		"svc/src/main/java/com/acme/domain", "svc/src/main/java/com/acme/application"))

	require.True(t, ok)
	assert.Equal(t, []string{"src/main/java/**/domain/..."}, patternsOf(t, starter.Policy(), "domain"))
}

func TestNewStarter_EveryLayerOfTheProposedPolicyMatchesAFolder(t *testing.T) {
	repository := []string{"internal/domain/x", "internal/application", "internal/userinterface/cli"}
	starter, ok := archpolicy.NewStarter([]string{"go"}, folders(repository...))
	require.True(t, ok)

	_, err := starter.Policy().AppliedTo(folders(repository...))

	require.NoError(t, err)
}

func TestNewStarter_TheLanguagesAreInTheOrderGivenWithoutDuplicates(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"typescript", "python", "typescript"}, folders("src/domain", "src/application"))

	require.True(t, ok)
	assert.Equal(t, []string{"src/domain/..."}, patternsOf(t, starter.Policy(), "domain"))
}

func TestConventionFolders(t *testing.T) {
	assert.Equal(t, []string{"internal/domain/...", "internal/application/...", "internal/infrastructure/...", "internal/userinterface/..."}, archpolicy.ConventionOf("go").Folders())
	assert.Equal(t, []string{"src/main/java/**/domain/...", "src/main/java/**/application/...", "src/main/java/**/infrastructure/...", "src/main/java/**/userinterface/..."}, archpolicy.ConventionOf("java").Folders())
	assert.Empty(t, archpolicy.ConventionOf("cobol").Folders())
}

func TestNewStarter_WithNoneOfTheFoldersItSaysSoAndNamesThem(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"go"}, folders("cmd/app", "pkg/util"))

	require.False(t, ok)
	absence := starter.AbsenceOf("go")
	assert.Empty(t, absence.Found())
	assert.Equal(t, "none of the folders gavel knows is there (internal/domain/..., internal/application/..., internal/infrastructure/..., internal/userinterface/...)", absence.Reason())
}

func TestNewStarter_WithOneFolderItSaysWhichOneIsThereAndThatTwoAreNeeded(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"go"}, folders("internal/domain/order", "cmd/app"))

	require.False(t, ok)
	absence := starter.AbsenceOf("go")
	assert.Equal(t, []string{"internal/domain/..."}, absence.Found())
	assert.Equal(t, "only internal/domain/... of the folders gavel knows is there, and 2 are needed (internal/domain/..., internal/application/..., internal/infrastructure/..., internal/userinterface/...)", absence.Reason())
}

func TestNewStarter_AbsenceOfALanguageWithoutConventionSaysGavelKnowsNone(t *testing.T) {
	starter, ok := archpolicy.NewStarter([]string{"cobol"}, folders("src/domain"))

	require.False(t, ok)
	assert.Equal(t, "gavel knows no layer folders for cobol", starter.AbsenceOf("cobol").Reason())
}
