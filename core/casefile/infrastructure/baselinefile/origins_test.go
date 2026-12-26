package baselinefile_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
)

func originOf(t *testing.T, source, place string) standing.Origin {
	t.Helper()
	if source == "" {
		return standing.NewOrigin(evidence.Source{}, place)
	}
	named, err := evidence.NewSource(source)
	require.NoError(t, err)
	return standing.NewOrigin(named, place)
}

func withOrigins(fingerprints []string, findingOrigins map[string]standing.Origin, ids []string, violationOrigins map[string]standing.Origin) standing.Standing {
	return standing.New(
		casefiletest.KnownFindings(fingerprints).WithOrigins(findingOrigins),
		standing.KnownViolations(ids).WithOrigins(violationOrigins),
		standing.Unmeasured(),
	)
}

func TestSavingWritesWhereEachKnownFindingAndViolationWasSeen(t *testing.T) {
	env := newFixture(t)
	repo := env.repository()
	toWrite := withOrigins(
		[]string{"fp2", "fp1", "fp3", "fp4"},
		map[string]standing.Origin{
			"fp1": originOf(t, "eslint", "frontend/app.ts"),
			"fp2": originOf(t, "", "backend/main.go"),
			"fp3": originOf(t, "clippy", ""),
		},
		[]string{"rule:b", "rule:a"},
		map[string]standing.Origin{"rule:a": originOf(t, "archtest", "frontend/src")},
	)

	require.NoError(t, env.seed(t, repo, "main", toWrite))

	assert.Equal(t, "fp1\teslint\tfrontend/app.ts\nfp2\t\tbackend/main.go\nfp3\tclippy\t\nfp4\n", env.read(t, "findings"))
	assert.Equal(t, "rule:a\tarchtest\tfrontend/src\nrule:b\n", env.read(t, "architecture"))
}

func TestWhereEachFindingAndViolationWasSeenSurvivesANewRepository(t *testing.T) {
	env := newFixture(t)
	toWrite := withOrigins(
		[]string{"fp1", "fp2", "fp3"},
		map[string]standing.Origin{
			"fp1": originOf(t, "eslint", "frontend/app.ts"),
			"fp2": originOf(t, "", "backend/main.go"),
		},
		[]string{"rule:a", "rule:b"},
		map[string]standing.Origin{"rule:a": originOf(t, "archtest", "frontend/src")},
	)
	require.NoError(t, env.seed(t, env.repository(), "main", toWrite))

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.Equal(t, toWrite.Findings().Origins(), found.Standing().Findings().Origins())
	assert.Equal(t, toWrite.Violations().Origins(), found.Standing().Violations().Origins())
	assert.ElementsMatch(t, []string{"fp1", "fp2", "fp3"}, found.Standing().Fingerprints())
}

func TestALineWithoutOriginsIsAKnownFindingWhoseOriginIsUnknown(t *testing.T) {
	env := newFixture(t)
	env.write(t, "findings", "fp1\nfp2\teslint\tapp.ts\n")

	found, err := env.find(t, env.repository(), "main")

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"fp1", "fp2"}, found.Standing().Fingerprints())
	assert.Equal(t, map[string]standing.Origin{"fp2": originOf(t, "eslint", "app.ts")}, found.Standing().Findings().Origins())
}

func TestALineWithAnotherNumberOfFieldsIsAnUnreadableFile(t *testing.T) {
	tests := []struct{ name, file, body string }{
		{name: "two fields in findings", file: "findings", body: "fp1\teslint\n"},
		{name: "four fields in findings", file: "findings", body: "fp1\teslint\ta.ts\textra\n"},
		{name: "two fields in architecture", file: "architecture", body: "rule:a\tarchtest\n"},
		{name: "four fields in architecture", file: "architecture", body: "rule:a\tarchtest\tsrc\textra\n"},
		{name: "a source that is not a name", file: "findings", body: "fp1\t \ta.ts\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			env := newFixture(t)
			env.write(t, "findings", "fp1\n")
			env.write(t, testCase.file, testCase.body)

			_, err := env.find(t, env.repository(), "main")

			require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
			assert.Contains(t, err.Error(), ".gavel/baseline/backend/"+testCase.file)
		})
	}
}
