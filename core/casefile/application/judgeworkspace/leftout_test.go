package judgeworkspace_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const leftOutProjectID = "22222222-2222-2222-2222-222222222222"

type listingCall struct {
	labels []string
	files  []string
}

type listingResolver struct {
	nobodyOwns
	listed map[string]bool
	err    error
	calls  []listingCall
}

func (r *listingResolver) FilesListedBy(_ context.Context, _ string, labels []string, files []string) (map[string]bool, error) {
	r.calls = append(r.calls, listingCall{labels: labels, files: files})
	if r.err != nil {
		return nil, r.err
	}
	read := make(map[string]bool, len(files))
	for _, file := range files {
		read[file] = r.listed[file]
	}
	return read, nil
}

type leftOutScene struct {
	workspace string
	baselines *casefiletest.Baselines
	resolver  *listingResolver
	logged    *bytes.Buffer
}

func newLeftOutScene(t *testing.T, files ...string) *leftOutScene {
	t.Helper()
	workspace := t.TempDir()
	for _, file := range files {
		path := filepath.Join(workspace, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	}
	return &leftOutScene{workspace: workspace, baselines: casefiletest.NewBaselines(), resolver: &listingResolver{}, logged: &bytes.Buffer{}}
}

func (scene *leftOutScene) accepted(t *testing.T, findings map[string]standing.Origin, violations map[string]standing.Origin) {
	t.Helper()
	fingerprints := make([]string, 0, len(findings))
	for fingerprint := range findings {
		fingerprints = append(fingerprints, fingerprint)
	}
	ids := make([]string, 0, len(violations))
	for id := range violations {
		ids = append(ids, id)
	}
	tenantID, err := tenant.ParseTenantID(localTenantID)
	require.NoError(t, err)
	projectID, err := projectvo.ParseProjectID(leftOutProjectID)
	require.NoError(t, err)
	reference := standing.New(casefiletest.KnownFindings(fingerprints).WithOrigins(findings), standing.KnownViolations(ids).WithOrigins(violations), standing.Unmeasured())
	casefiletest.SeedBaseline(t, scene.baselines, tenantID, projectID, "main", reference)
}

func (scene *leftOutScene) find(t *testing.T, collected collectevidence.Result) []finalize.NotLookedAt {
	t.Helper()
	leftOut := judgeworkspace.LeftOut{
		Baselines: scene.baselines,
		Files:     osFiles{},
		Resolver:  scene.resolver,
		Log:       slog.New(slog.NewTextHandler(scene.logged, nil)),
	}
	return leftOut.Find(t.Context(), judgeworkspace.LookingFor{
		Workspace:     scene.workspace,
		TenantID:      localTenantID,
		ProjectID:     leftOutProjectID,
		Branch:        "main",
		TargetPattern: "//...",
	}, collected)
}

func originOfTool(t *testing.T, source, place string) standing.Origin {
	t.Helper()
	return standing.NewOrigin(casefiletest.Source(t, source), place)
}

func toolReported(source string) evidencedto.Evidence {
	return evidencedto.Evidence{Subtype: evidence.SubtypeCodeQuality.String(), Source: source, CollectedAt: time.Unix(1700000000, 0).UTC(), Findings: []evidencedto.Finding{}}
}

func checkerReported(source string) evidencedto.Evidence {
	return evidencedto.Evidence{Subtype: evidence.SubtypeArchitecture.String(), Source: source, CollectedAt: time.Unix(1700000000, 0).UTC(), Architecture: &evidencedto.Architecture{}}
}

func collectedWith(labels map[string][]string, evidences ...evidencedto.Evidence) collectevidence.Result {
	return collectevidence.Result{Evidences: evidences, LabelsBySource: labels}
}

func collectedInPackages(packages map[string][]string, evidences ...evidencedto.Evidence) collectevidence.Result {
	return collectevidence.Result{Evidences: evidences, PackagesBySource: packages}
}

func TestWhatNobodyLookedAtIsAFileThatNoTargetThatReportedListsInItsAttributes(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/kept.go", "pkg/skipped.go")
	scene.accepted(t, map[string]standing.Origin{
		"a": originOfTool(t, "golangci-lint", "pkg/kept.go"),
		"b": originOfTool(t, "golangci-lint", "pkg/skipped.go"),
	}, nil)
	scene.resolver.listed = map[string]bool{"pkg/kept.go": true}

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//pkg:kept"}}, toolReported("golangci-lint")))

	assert.Equal(t, []finalize.NotLookedAt{{Source: "golangci-lint", Place: "pkg/skipped.go"}}, left)
	require.Len(t, scene.resolver.calls, 1)
	assert.Equal(t, []string{"//pkg:kept"}, scene.resolver.calls[0].labels)
	assert.Equal(t, []string{"pkg/kept.go", "pkg/skipped.go"}, scene.resolver.calls[0].files)
}

func TestEachToolIsAskedAboutApartWithItsOwnTargets(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go", "web/a.ts")
	scene.accepted(t, map[string]standing.Origin{
		"a": originOfTool(t, "golangci-lint", "pkg/a.go"),
		"b": originOfTool(t, "eslint", "web/a.ts"),
	}, nil)
	scene.resolver.listed = map[string]bool{"pkg/a.go": true, "web/a.ts": true}

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//pkg:a"}, "eslint": {"//web:a"}}, toolReported("golangci-lint"), toolReported("eslint")))

	assert.Empty(t, left)
	require.Len(t, scene.resolver.calls, 2)
	byLabel := map[string]listingCall{scene.resolver.calls[0].labels[0]: scene.resolver.calls[0], scene.resolver.calls[1].labels[0]: scene.resolver.calls[1]}
	assert.Equal(t, []string{"pkg/a.go"}, byLabel["//pkg:a"].files)
	assert.Equal(t, []string{"web/a.ts"}, byLabel["//web:a"].files)
}

func TestWhatTheRunSeesAgainIsNotAskedAbout(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go")
	scene.accepted(t, map[string]standing.Origin{"a": originOfTool(t, "golangci-lint", "pkg/a.go")}, nil)
	seen := toolReported("golangci-lint")
	seen.Findings = []evidencedto.Finding{{Tool: "golangci-lint", RuleID: "r", Severity: "error", FilePath: "pkg/a.go", Line: 1, Message: "m", FingerprintID: "a"}}

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//pkg:a"}}, seen))

	assert.Empty(t, left)
	assert.Empty(t, scene.resolver.calls)
}

func TestWithoutABaselineThereIsNothingToAskAndNoBazelCommand(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go")

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//pkg:a"}}, toolReported("golangci-lint")))

	assert.Empty(t, left)
	assert.Empty(t, scene.resolver.calls)
}

func TestAToolThatSubmittedNothingIsNotAskedAbout(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go")
	scene.accepted(t, map[string]standing.Origin{"a": originOfTool(t, "golangci-lint", "pkg/a.go")}, nil)

	left := scene.find(t, collectedWith(map[string][]string{"eslint": {"//web:a"}}, toolReported("eslint")))

	assert.Empty(t, left)
	assert.Empty(t, scene.resolver.calls)
}

func TestAFileThatDoesNotExistAnyMoreWasFixedAndIsNotAskedAbout(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go")
	scene.accepted(t, map[string]standing.Origin{"a": originOfTool(t, "golangci-lint", "pkg/deleted.go")}, nil)

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//pkg:a"}}, toolReported("golangci-lint")))

	assert.Empty(t, left)
	assert.Empty(t, scene.resolver.calls)
}

func TestWhenBazelCannotAnswerNothingThatWasAskedAboutIsResolved(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go", "pkg/b.go")
	scene.accepted(t, map[string]standing.Origin{
		"a": originOfTool(t, "golangci-lint", "pkg/a.go"),
		"b": originOfTool(t, "golangci-lint", "pkg/b.go"),
	}, nil)
	scene.resolver.err = errors.New("bazel query failed")

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//pkg:a"}}, toolReported("golangci-lint")))

	assert.Equal(t, []finalize.NotLookedAt{{Source: "golangci-lint", Place: "pkg/a.go"}, {Source: "golangci-lint", Place: "pkg/b.go"}}, left)
	assert.Contains(t, scene.logged.String(), "level=WARN")
	assert.Contains(t, scene.logged.String(), "bazel query failed")
}

func TestAToolThatReportedOnNoTargetLooksedAtNothing(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/a.go")
	scene.accepted(t, map[string]standing.Origin{"a": originOfTool(t, "golangci-lint", "pkg/a.go")}, nil)

	left := scene.find(t, collectedWith(nil, toolReported("golangci-lint")))

	assert.Equal(t, []finalize.NotLookedAt{{Source: "golangci-lint", Place: "pkg/a.go"}}, left)
	assert.Empty(t, scene.resolver.calls, "there is no target to ask about")
}

func TestAViolationIsLeftOutWhenTheCheckerReportedInNoFileOfItsPackage(t *testing.T) {
	scene := newLeftOutScene(t, "arch/domain/a/BUILD.bazel", "arch/domain/b/BUILD", "arch/domain/c/BUILD.bazel")
	scene.accepted(t, nil, map[string]standing.Origin{
		"seen":   originOfTool(t, "archtest (go)", "arch/domain/a"),
		"left":   originOfTool(t, "archtest (go)", "arch/domain/b"),
		"nested": originOfTool(t, "archtest (go)", "arch/domain/c"),
	})

	left := scene.find(t, collectedInPackages(map[string][]string{"archtest (go)": {"arch/domain/a", "arch/domain/c/sub"}}, checkerReported("archtest (go)")))

	assert.Equal(t, []finalize.NotLookedAt{{Source: "archtest (go)", Place: "arch/domain/b"}, {Source: "archtest (go)", Place: "arch/domain/c"}}, left)
	assert.Empty(t, scene.resolver.calls, "a violation is asked about without a Bazel command")
}

func TestAViolationOfAPackageWithoutBuildFileWasFixedWhetherOrNotTheFolderStays(t *testing.T) {
	scene := newLeftOutScene(t, "arch/domain/a/BUILD.bazel", "arch/domain/gone/sub/BUILD.bazel", "arch/domain/gone/a.go")
	scene.accepted(t, nil, map[string]standing.Origin{
		"gone":    originOfTool(t, "archtest (go)", "arch/domain/gone"),
		"nowhere": originOfTool(t, "archtest (go)", "arch/domain/nowhere"),
	})

	left := scene.find(t, collectedInPackages(map[string][]string{"archtest (go)": {"arch/domain/a"}}, checkerReported("archtest (go)")))

	assert.Empty(t, left)
}

func TestAFindingOfABridgeWasLookedAtWhenTheBridgeReportedInThePackageThatOwnsTheFile(t *testing.T) {
	scene := newLeftOutScene(t, "app/BUILD.bazel", "app/sub/a.sh", "web/BUILD.bazel", "web/b.sh")
	scene.accepted(t, map[string]standing.Origin{
		"in":  originOfTool(t, "mark", "app/sub/a.sh"),
		"out": originOfTool(t, "mark", "web/b.sh"),
	}, nil)

	left := scene.find(t, collectedInPackages(map[string][]string{"mark": {"app"}}, toolReported("mark")))

	assert.Equal(t, []finalize.NotLookedAt{{Source: "mark", Place: "web/b.sh"}}, left)
	assert.Empty(t, scene.resolver.calls, "nobody knows which attributes a bridge reads")
}

func TestAToolWhoseNameIsNotTheOneOfGavelYamlIsAskedAboutAsItReported(t *testing.T) {
	scene := newLeftOutScene(t, "pkg/A.java")
	scene.accepted(t, map[string]standing.Origin{"a": originOfTool(t, "PMD", "pkg/A.java")}, nil)
	scene.resolver.listed = map[string]bool{"pkg/A.java": true}

	left := scene.find(t, collectedWith(map[string][]string{"PMD": {"//pkg:a"}}, toolReported("PMD")))

	assert.Empty(t, left)
	require.Len(t, scene.resolver.calls, 1)
}

func TestWhatIsLeftOutIsSaidInOrder(t *testing.T) {
	scene := newLeftOutScene(t, "z/z.go", "a/a.go")
	scene.accepted(t, map[string]standing.Origin{
		"z": originOfTool(t, "golangci-lint", "z/z.go"),
		"a": originOfTool(t, "golangci-lint", "a/a.go"),
	}, nil)

	left := scene.find(t, collectedWith(map[string][]string{"golangci-lint": {"//q:q"}}, toolReported("golangci-lint")))

	places := make([]string, 0, len(left))
	for _, each := range left {
		places = append(places, each.Place)
	}
	assert.Equal(t, []string{"a/a.go", "z/z.go"}, places)
	assert.False(t, strings.Contains(scene.logged.String(), "level=ERROR"))
}
