package standing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func seenWithFormerNames(former map[string]string, ids ...string) standing.Standing {
	return standing.New(standing.UnknownFindings(), standing.KnownViolations(ids).FormerlyKnownAs(former), standing.Unmeasured())
}

func storedViolations(ids ...string) standing.Standing {
	return standing.New(standing.UnknownFindings(), standing.KnownViolations(ids), standing.Unmeasured())
}

func TestRenamedAfterReplacesAFormerNameByTheViolationsThatAnswerToIt(t *testing.T) {
	current := seenWithFormerNames(map[string]string{"r:ui/a->infra/x": "r:ui:infra", "r:ui/b->infra/y": "r:ui:infra"}, "r:ui/a->infra/x", "r:ui/b->infra/y")

	renamed := storedViolations("r:ui:infra", "r:other:pair").RenamedAfter(current)

	assert.Equal(t, []string{"r:other:pair", "r:ui/a->infra/x", "r:ui/b->infra/y"}, renamed.ViolationIDs())
	assert.True(t, renamed.Violations().IsKnown())
}

func TestRenamedAfterKeepsWhatTheCurrentDoesNotMention(t *testing.T) {
	current := seenWithFormerNames(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x")

	renamed := storedViolations("r:db:infra").RenamedAfter(current)

	assert.Equal(t, []string{"r:db:infra"}, renamed.ViolationIDs())
}

func TestRenamedAfterIsIdempotent(t *testing.T) {
	current := seenWithFormerNames(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x")

	once := storedViolations("r:ui:infra").RenamedAfter(current)

	assert.Equal(t, once, once.RenamedAfter(current))
}

func TestRenamedAfterLeavesUnknownViolationsUnknown(t *testing.T) {
	current := seenWithFormerNames(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x")

	renamed := standing.Standing{}.RenamedAfter(current)

	assert.False(t, renamed.Violations().IsKnown())
}

func TestRenamedAfterAStandingWithoutFormerNamesChangesNothing(t *testing.T) {
	stored := storedViolations("r:ui:infra")

	assert.Equal(t, stored, stored.RenamedAfter(storedViolations("r:ui:infra")))
	assert.Equal(t, stored, stored.RenamedAfter(standing.Standing{}))
}

func TestRenamedAfterKeepsTheFindingsAndTheCoverage(t *testing.T) {
	stored := standing.New(casefiletest.KnownFindings([]string{"fp"}), standing.KnownViolations([]string{"r:ui:infra"}), measured(t, 70))
	current := seenWithFormerNames(map[string]string{"r:ui/a->infra/x": "r:ui:infra"}, "r:ui/a->infra/x")

	renamed := stored.RenamedAfter(current)

	assert.Equal(t, []string{"fp"}, renamed.Fingerprints())
	assert.Equal(t, stored.Coverage(), renamed.Coverage())
}

func TestFormerlyKnownAsCopiesTheMap(t *testing.T) {
	former := map[string]string{"r:ui/a->infra/x": "r:ui:infra"}
	current := seenWithFormerNames(former, "r:ui/a->infra/x")

	former["r:ui/a->infra/x"] = "r:other:pair"

	assert.Equal(t, []string{"r:ui/a->infra/x"}, storedViolations("r:ui:infra").RenamedAfter(current).ViolationIDs())
}

func TestFormerlyKnownAsDoesNotChangeTheReceiver(t *testing.T) {
	plain := standing.KnownViolations([]string{"a"})

	plain.FormerlyKnownAs(map[string]string{"a": "b"})

	assert.Equal(t, standing.KnownViolations([]string{"a"}), plain)
}
