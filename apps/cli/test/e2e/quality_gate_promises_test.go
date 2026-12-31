//go:build e2e

package e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	gateBridgeBuild = "exports_files([\"mark.sh\"])\n"

	gateBridgeAspect = `load("@gavel_tools//lint:bridge.bzl", "GAVEL_ATTR_ASPECTS", "gavel_forward", "gavel_output_name", "gavel_submission")

def _impl(target, ctx):
    if ctx.label.workspace_name or ctx.rule.kind != "go_library" or ctx.label.package == "":
        return gavel_forward(ctx)
    srcs = [f for src in ctx.rule.attr.srcs for f in src.files.to_list() if f.is_source]
    sarif = ctx.actions.declare_file(gavel_output_name(ctx.label, ".mark.sarif"))
    ctx.actions.run_shell(
        inputs = srcs + [ctx.file._script],
        outputs = [sarif],
        command = "sh %s %s \"$@\"" % (ctx.file._script.path, sarif.path),
        arguments = [f.path for f in srcs],
        mnemonic = "Mark",
    )
    return gavel_submission(ctx, sarif)

mark_aspect = aspect(
    implementation = _impl,
    attr_aspects = GAVEL_ATTR_ASPECTS,
    attrs = {"_script": attr.label(default = "//tools/lint:mark.sh", allow_single_file = True)},
)
`

	gateBridgeScript = `out=$1
shift
awk -v out="$out" '
BEGIN {
    printf "{\"version\":\"2.1.0\",\"runs\":[{\"tool\":{\"driver\":{\"name\":\"mark\"}},\"results\":[" > out
    first = 1
}
{
    position = index($0, "// @")
    if (position == 0) next
    rest = substr($0, position + 4)
    split(rest, words, " ")
    level = words[1]
    if (level != "error" && level != "warning" && level != "note") next
    text = substr(rest, length(level) + 2)
    if (!first) printf "," > out
    first = 0
    printf "{\"ruleId\":\"mark/m\",\"level\":\"%s\",\"message\":{\"text\":\"%s\"},\"locations\":[{\"physicalLocation\":{\"artifactLocation\":{\"uri\":\"%s\"},\"region\":{\"startLine\":%d}}}]}", level, text, FILENAME, FNR > out
}
END {
    printf "],\"invocations\":[{\"executionSuccessful\":true}]}]}" > out
}' "$@"
`

	gateRepeatScript = `out=$1
shift
awk -v out="$out" '
BEGIN {
    printf "{\"version\":\"2.1.0\",\"runs\":[{\"tool\":{\"driver\":{\"name\":\"mark\"}},\"results\":[" > out
    first = 1
}
{
    position = index($0, "// @")
    if (position == 0) next
    count = split(substr($0, position + 4), items, " ; ")
    for (i = 1; i <= count; i++) {
        split(items[i], words, " ")
        head = words[1]
        text = substr(items[i], length(head) + 2)
        level = head
        region = "\"startLine\":" FNR
        at = index(head, ":")
        if (at > 0) {
            level = substr(head, 1, at - 1)
            region = region ",\"startColumn\":" substr(head, at + 1)
        }
        if (level != "error" && level != "warning" && level != "note") continue
        if (!first) printf "," > out
        first = 0
        printf "{\"ruleId\":\"mark/m\",\"level\":\"%s\",\"message\":{\"text\":\"%s\"},\"locations\":[{\"physicalLocation\":{\"artifactLocation\":{\"uri\":\"%s\"},\"region\":{%s}}}]}", level, text, FILENAME, region > out
    }
}
END {
    printf "],\"invocations\":[{\"executionSuccessful\":true}]}]}" > out
}' "$@"
`

	gateRulesOfOneProject = "name: example-go-repo\nprojects:\n    - name: gate\n      pattern: //clean/...\n      tooling:\n        go: [golangci-lint, archtest]\n"
)

var gateBridgeLines = []string{
	"bridges:",
	"  - name: mark",
	`    aspect: "//tools/lint:mark.bzl%mark_aspect"`,
	"    sarif_suffix: .mark.sarif",
}

func gateBridgeScene(t *testing.T, workspace string) {
	t.Helper()
	createdFile(t, workspace, "tools/lint/BUILD.bazel", gateBridgeBuild)
	createdFile(t, workspace, "tools/lint/mark.bzl", gateBridgeAspect)
	createdFile(t, workspace, "tools/lint/mark.sh", gateBridgeScript)
}

func gateRepeatScene(t *testing.T, workspace string) {
	t.Helper()
	createdFile(t, workspace, "tools/lint/BUILD.bazel", gateBridgeBuild)
	createdFile(t, workspace, "tools/lint/mark.bzl", gateBridgeAspect)
	createdFile(t, workspace, "tools/lint/mark.sh", gateRepeatScript)
}

func gateMarkedSource(markers ...string) string {
	var body strings.Builder
	for _, marker := range markers {
		body.WriteString("\t// @" + marker + "\n")
	}
	return "// Package clean is marked.\npackage clean\n\n// Add returns the sum of a and b.\nfunc Add(a, b int) int {\n" + body.String() + "\treturn a + b\n}\n"
}

func gateNeverCalled(statements int) string {
	return "\n// Idle is never called.\nfunc Idle() int {\n" + judgeStatements(statements) + "}\n"
}

func gateImporting(pkg, imported string) string {
	return "package " + pkg + "\n\nimport _ \"" + judgeSceneModule + imported + "\"\n"
}

func gateConfigWith(t *testing.T, name, rulesAfterTooling string) string {
	t.Helper()
	return declared(t, name, gateRulesOfOneProject+rulesAfterTooling)
}

func TestQualityGatePromises(t *testing.T) {
	t.Run("quality-gate-01 when one rule is not met the verdict is fail and the others still pass", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gate := judgeLines("findings:", "    max_error: 0", "coverage:", "    min: 50", "architecture_violations:", "    max: 0")
		config := declared(t, "gate01", declaration(judgeProject("gate01", "//clean/...", goTools, gate)))

		whole, wholeRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, wholeRun.ExitCode, "stdout: %s\nstderr: %s", wholeRun.Stdout, wholeRun.Stderr)
		require.Equal(t, "pass", judgeOnly(t, whole).Verdict)

		appendedToFile(t, workspace, "clean/clean.go", gateNeverCalled(10))
		broken, brokenRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, brokenRun.ExitCode, "stdout: %s\nstderr: %s", brokenRun.Stdout, brokenRun.Stderr)
		project := judgeOnly(t, broken)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "passed", project.ruling("code_quality").State)
		assert.Equal(t, "passed", project.ruling("architecture").State)
		assert.Equal(t, "failed", project.ruling("coverage").State)
		assert.Contains(t, project.ruling("coverage").Detail, "(min 50.0%)")
	})

	t.Run("quality-gate-02 a rule for which the run collected nothing fails", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gate := judgeLines("architecture_violations:", "    max: 0", "license:", "    forbidden: [GPL-3.0]")
		withArchtest := declared(t, "gate02-with", declaration(judgeProject("gate02", "//clean/...", goTools, gate)))
		withoutArchtest := declared(t, "gate02-without", declaration(judgeProject("gate02", "//clean/...", "go: [golangci-lint]", gate)))

		with, withRun := judgeAnswer(t, workspace, withArchtest, "--no-baseline-update")
		without, withoutRun := judgeAnswer(t, workspace, withoutArchtest, "--no-baseline-update")

		assert.Equal(t, 1, withRun.ExitCode, "stdout: %s\nstderr: %s", withRun.Stdout, withRun.Stderr)
		assert.Equal(t, "passed", judgeOnly(t, with).ruling("architecture").State, "with archtest the architecture rule has its evidence")
		assert.Equal(t, 1, withoutRun.ExitCode, "stdout: %s\nstderr: %s", withoutRun.Stdout, withoutRun.Stderr)
		project := judgeOnly(t, without)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("architecture").State)
		assert.Equal(t, "no architecture evidence was submitted", project.ruling("architecture").Detail)
		assert.Equal(t, "failed", project.ruling("license").State)
		assert.Equal(t, "no license evidence was submitted", project.ruling("license").Detail)
	})

	t.Run("quality-gate-03, quality-gate-04 and quality-gate-05 how many new findings of each severity the findings rule allows", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gateBridgeScene(t, workspace)
		projectWith := func(name, gate string) string {
			return declared(t, name, declaration(judgeProject("gate03", "//clean/...", goTools, gate, gateBridgeLines...)))
		}
		nothing := projectWith("gate03-nothing", judgeLines("findings:"))
		emptyMap := projectWith("gate03-empty", judgeLines("findings: {}"))
		twoWarnings := projectWith("gate03-two", judgeLines("findings:", "    max_warning: 2"))
		fiveWarnings := projectWith("gate03-five", judgeLines("findings:", "    max_warning: 5"))

		seeding, seedingRun := judgeAnswer(t, workspace, nothing)
		require.Equal(t, 0, seedingRun.ExitCode, "stdout: %s\nstderr: %s", seedingRun.Stdout, seedingRun.Stderr)
		require.Equal(t, "pass", judgeOnly(t, seeding).Verdict)
		require.Len(t, fingerprintsIn(baselineFilesOf(t, workspace, "gate03")["findings"]), 0)

		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1", "warning w2"))
		allowed, allowedRun := judgeAnswer(t, workspace, twoWarnings, "--no-baseline-update")
		assert.Equal(t, 0, allowedRun.ExitCode, "stdout: %s\nstderr: %s", allowedRun.Stdout, allowedRun.Stderr)
		assert.Equal(t, "passed", judgeOnly(t, allowed).ruling("code_quality").State)
		require.NotNil(t, judgeOnly(t, allowed).FindingsCount)
		assert.Equal(t, 2, *judgeOnly(t, allowed).FindingsCount)

		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1", "warning w2", "warning w3"))
		over, overRun := judgeAnswer(t, workspace, twoWarnings, "--no-baseline-update")
		assert.Equal(t, 1, overRun.ExitCode, "stdout: %s\nstderr: %s", overRun.Stdout, overRun.Stderr)
		assert.Equal(t, "fail", judgeOnly(t, over).Verdict)
		assert.Equal(t, "3 warnings (max 2)", judgeOnly(t, over).ruling("code_quality").Detail)

		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("note n1"))
		for name, config := range map[string]string{"findings:": nothing, "findings: {}": emptyMap} {
			zero, zeroRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
			assert.Equal(t, 1, zeroRun.ExitCode, "%s\nstdout: %s\nstderr: %s", name, zeroRun.Stdout, zeroRun.Stderr)
			assert.Equal(t, "fail", judgeOnly(t, zero).Verdict, name)
			assert.Equal(t, "1 findings (max 0)", judgeOnly(t, zero).ruling("code_quality").Detail, name)
		}

		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1"))
		warned, warnedRun := judgeAnswer(t, workspace, fiveWarnings, "--no-baseline-update")
		assert.Equal(t, 0, warnedRun.ExitCode, "stdout: %s\nstderr: %s", warnedRun.Stdout, warnedRun.Stderr)
		assert.Equal(t, "pass", judgeOnly(t, warned).Verdict)

		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("warning w1", "error e1"))
		errored, erroredRun := judgeAnswer(t, workspace, fiveWarnings, "--no-baseline-update")
		assert.Equal(t, 1, erroredRun.ExitCode, "stdout: %s\nstderr: %s", erroredRun.Stdout, erroredRun.Stderr)
		assert.Equal(t, "fail", judgeOnly(t, errored).Verdict)
		assert.Equal(t, "1 error (max 0)", judgeOnly(t, errored).ruling("code_quality").Detail)

		oneNote := projectWith("gate03-note", judgeLines("findings:", "    max_note: 1"))
		changedFile(t, workspace, "clean/clean.go", gateMarkedSource("note n1"))
		noted, notedRun := judgeAnswer(t, workspace, oneNote, "--no-baseline-update")
		assert.Equal(t, 0, notedRun.ExitCode, "stdout: %s\nstderr: %s", notedRun.Stdout, notedRun.Stderr)
		assert.Equal(t, "pass", judgeOnly(t, noted).Verdict)

		for config, detail := range map[string]string{oneNote: "2 notes (max 1)", fiveWarnings: "2 notes (max 0)"} {
			changedFile(t, workspace, "clean/clean.go", gateMarkedSource("note n1", "note n2"))
			excess, excessRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
			assert.Equal(t, 1, excessRun.ExitCode, "stdout: %s\nstderr: %s", excessRun.Stdout, excessRun.Stderr)
			assert.Equal(t, "fail", judgeOnly(t, excess).Verdict)
			assert.Equal(t, detail, judgeOnly(t, excess).ruling("code_quality").Detail)
		}
	})

	t.Run("quality-gate-06 a project with no quality gate says that nothing was demanded", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "gate06", declaration(
			judgeProject("gated", "//clean/...", goTools, strictFindingsGate),
			judgeProject("ungated", "//clean:all", goTools, ""),
		))

		answer, run := judgeAnswer(t, workspace, config, "--no-baseline-update")
		asText := judgeWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		gated, ungated := answer.named(t, "gated"), answer.named(t, "ungated")
		assert.Equal(t, "gavel.yaml", gated.GateFrom)
		_, gatedNoted := gated.noteWith("no_quality_gate")
		assert.False(t, gatedNoted)
		assert.Equal(t, "none", ungated.GateFrom)
		note, found := ungated.noteWith("no_quality_gate")
		require.True(t, found, "notes: %+v", ungated.Notes)
		assert.Contains(t, note.Text, "No quality gate is set for ungated: nothing was demanded")
		assert.Contains(t, asText.Stdout, "No quality gate is set for ungated: nothing was demanded")
		assert.Contains(t, asText.Stdout, "judged without a quality gate")
		assert.NotContains(t, asText.Stdout, "No quality gate is set for gated")
	})

	t.Run("quality-gate-07 and quality-gate-08 a gate with no rules, or a rule without its number, is an error before anything is analysed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		project := func(gate string) string {
			return "name: example-go-repo\nprojects:\n    - name: gate07\n      pattern: //clean/...\n      tooling:\n        go: [golangci-lint, archtest]\n      quality_gate:" + gate
		}
		refused := map[string]struct{ gate, message string }{
			"quality_gate alone":      {"\n", `projects[0] "gate07": quality_gate: has no rules`},
			"quality_gate empty":      {" {}\n", `projects[0] "gate07": quality_gate: has no rules`},
			"coverage alone":          {"\n        coverage:\n", `projects[0] "gate07": coverage: invalid gate policy rule: threshold "min" is required`},
			"new_code_coverage alone": {"\n        new_code_coverage:\n", `projects[0] "gate07": new_code_coverage: invalid gate policy rule: threshold "min" is required`},
			"architecture alone":      {"\n        architecture_violations:\n", `projects[0] "gate07": architecture_violations: invalid gate policy rule: threshold "max" is required`},
		}

		control := judgeWith(t, workspace, declared(t, "gate07-control", project("\n        coverage:\n            min: 0\n")), "--no-baseline-update")
		assert.Equal(t, 0, control.ExitCode, "a gate with a rule and its number is judged\nstdout: %s\nstderr: %s", control.Stdout, control.Stderr)

		for name, scene := range refused {
			result := judgeWith(t, workspace, declared(t, "gate07-"+strings.ReplaceAll(name, " ", "-"), project(scene.gate)))

			assert.Equal(t, 1, result.ExitCode, "%s\nstdout: %s\nstderr: %s", name, result.Stdout, result.Stderr)
			assert.Contains(t, result.Stdout+result.Stderr, scene.message, name)
			assert.NotContains(t, result.Stdout, "▸", name)
			assert.NotContains(t, result.Stdout, "VERDICT", name)
		}
		judgeNothingIn(t, workspace, "baseline")
	})

	t.Run("quality-gate-09 coverage below the minimum fails the rule, also when it was already there", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "cover", judgeCoverageSource("cover", 10, 2), judgeCoverageTest("cover"))
		lowBar := declared(t, "gate09-low", declaration(judgeProject("gate09", "//cover/...", goTools, judgeLines("coverage:", "    min: 60"))))
		highBar := declared(t, "gate09-high", declaration(judgeProject("gate09", "//cover/...", goTools, judgeLines("coverage:", "    min: 80"))))

		accepted, acceptedRun := judgeAnswer(t, workspace, lowBar)
		require.Equal(t, 0, acceptedRun.ExitCode, "stdout: %s\nstderr: %s", acceptedRun.Stdout, acceptedRun.Stderr)
		require.NotNil(t, judgeOnly(t, accepted).CoveragePercent)
		require.Equal(t, 70.0, *judgeOnly(t, accepted).CoveragePercent)
		require.NotEmpty(t, baselineFilesOf(t, workspace, "gate09")["coverage"], "the 70 % is in the baseline")

		short, shortRun := judgeAnswer(t, workspace, highBar, "--no-baseline-update")

		assert.Equal(t, 1, shortRun.ExitCode, "stdout: %s\nstderr: %s", shortRun.Stdout, shortRun.Stderr)
		assert.Equal(t, "fail", judgeOnly(t, short).Verdict)
		assert.Equal(t, "failed", judgeOnly(t, short).ruling("coverage").State)
		assert.Equal(t, "70.0% coverage (min 80.0%)", judgeOnly(t, short).ruling("coverage").Detail)
	})

	t.Run("quality-gate-10 when coverage could not be measured the coverage rule fails", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "untested", judgeCleanSource("untested"), "")
		gate := judgeLines("coverage:", "    min: 0")
		config := declared(t, "gate10", declaration(
			judgeProject("tested", "//clean/...", goTools, gate),
			judgeProject("untested", "//untested/...", goTools, gate),
		))

		answer, run := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, run.ExitCode, "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
		tested, untested := answer.named(t, "tested"), answer.named(t, "untested")
		assert.Equal(t, "passed", tested.ruling("coverage").State, "with tests the minimum 0 is met")
		assert.Equal(t, "fail", untested.Verdict)
		assert.Equal(t, "failed", untested.ruling("coverage").State)
		assert.Equal(t, "coverage was not measured: no tests found", untested.ruling("coverage").Detail)
	})

	t.Run("quality-gate-11 coverage that an earlier run left on disk is not counted", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "ghost", judgeCleanSource("ghost"), judgeCleanTest("ghost"))
		config := declared(t, "gate11", declaration(judgeProject("gate11", "//ghost/...", goTools, judgeLines("coverage:", "    min: 0"))))

		measured, measuredRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, measuredRun.ExitCode, "stdout: %s\nstderr: %s", measuredRun.Stdout, measuredRun.Stderr)
		require.NotNil(t, judgeOnly(t, measured).CoveragePercent)
		require.Equal(t, 100.0, *judgeOnly(t, measured).CoveragePercent)

		require.NoError(t, os.Remove(filepath.Join(workspace, "ghost", "ghost_test.go")))
		changedFile(t, workspace, "ghost/BUILD.bazel", judgeSceneBuild("ghost", []string{"ghost.go"}, false))
		after, afterRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, afterRun.ExitCode, "stdout: %s\nstderr: %s", afterRun.Stdout, afterRun.Stderr)
		assert.Nil(t, judgeOnly(t, after).CoveragePercent)
		assert.Equal(t, "failed", judgeOnly(t, after).ruling("coverage").State)
		assert.Equal(t, "coverage was not measured: no tests found", judgeOnly(t, after).ruling("coverage").Detail)
	})

	t.Run("quality-gate-12 a source file that no test runs counts as not covered", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "group/keep", judgeCleanSource("keep"), judgeCleanTest("keep"))
		config := declared(t, "gate12", declaration(judgeProject("gate12", "//group/...", goTools, judgeLines("coverage:", "    min: 0"))))

		before, beforeRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, beforeRun.ExitCode, "stdout: %s\nstderr: %s", beforeRun.Stdout, beforeRun.Stderr)
		require.NotNil(t, judgeOnly(t, before).CoveragePercent)
		require.Equal(t, 100.0, *judgeOnly(t, before).CoveragePercent)

		judgeScenePackage(t, workspace, "group/idle", "// Package idle has a long function no test runs.\npackage idle\n\n// Idle is never called.\nfunc Idle() int {\n"+judgeStatements(20)+"}\n", "")
		after, afterRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, afterRun.ExitCode, "stdout: %s\nstderr: %s", afterRun.Stdout, afterRun.Stderr)
		require.NotNil(t, judgeOnly(t, after).CoveragePercent)
		assert.InDelta(t, 100.0/23, *judgeOnly(t, after).CoveragePercent, 0.001, "1 line of 23 is run")
	})

	t.Run("quality-gate-13 and quality-gate-26 a coverage that does not reach the minimum is not rounded up to it, and one that equals it passes", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "cover", judgeCoverageSource("cover", 319, 77), judgeCoverageTest("cover"))
		below := declared(t, "gate13", declaration(judgeProject("gate13", "//cover/...", goTools, judgeLines("coverage:", "    min: 80"))))

		short, shortRun := judgeAnswer(t, workspace, below, "--no-baseline-update")
		asText := judgeWith(t, workspace, below, "--no-baseline-update")

		assert.Equal(t, 1, shortRun.ExitCode, "stdout: %s\nstderr: %s", shortRun.Stdout, shortRun.Stderr)
		require.NotNil(t, judgeOnly(t, short).CoveragePercent)
		assert.InDelta(t, 79.95, *judgeOnly(t, short).CoveragePercent, 0.001, "323 of 404 lines")
		assert.Equal(t, "failed", judgeOnly(t, short).ruling("coverage").State)
		assert.Equal(t, "79.9% coverage (min 80.0%)", judgeOnly(t, short).ruling("coverage").Detail)
		assert.Contains(t, asText.Stdout, "79.9% coverage")
		assert.NotContains(t, asText.Stdout, "80.0% coverage")

		changedFile(t, workspace, "cover/cover.go", judgeCoverageSource("cover", 25, 17))
		exact := declared(t, "gate26-exact", declaration(judgeProject("gate26", "//cover/...", goTools, judgeLines("coverage:", "    min: 58"))))
		above := declared(t, "gate26-above", declaration(judgeProject("gate26", "//cover/...", goTools, judgeLines("coverage:", "    min: 58.01"))))
		met, metRun := judgeAnswer(t, workspace, exact, "--no-baseline-update")
		missed, missedRun := judgeAnswer(t, workspace, above, "--no-baseline-update")

		assert.Equal(t, 0, metRun.ExitCode, "stdout: %s\nstderr: %s", metRun.Stdout, metRun.Stderr)
		require.NotNil(t, judgeOnly(t, met).CoveragePercent)
		assert.Equal(t, 58.0, *judgeOnly(t, met).CoveragePercent, "29 of 50 lines")
		assert.Equal(t, "passed", judgeOnly(t, met).ruling("coverage").State)
		assert.Equal(t, 1, missedRun.ExitCode, "stdout: %s\nstderr: %s", missedRun.Stdout, missedRun.Stderr)
		assert.Equal(t, "failed", judgeOnly(t, missed).ruling("coverage").State)
	})

	t.Run("quality-gate-14 with min_delta 0 coverage lower than the baseline fails the rule", func(t *testing.T) {
		workspace := usableWorkspace(t)
		both := judgeCoverageSource("pair", 4, 4)
		bothTested := "package pair\n\nimport \"testing\"\n\nfunc TestC(t *testing.T) {\n\tif C() == 0 {\n\t\tt.Fatal(\"c\")\n\t}\n}\n\nfunc TestU(t *testing.T) {\n\tif U() == 0 {\n\t\tt.Fatal(\"u\")\n\t}\n}\n"
		judgeScenePackage(t, workspace, "pair", both, bothTested)
		config := declared(t, "gate14", declaration(judgeProject("gate14", "//pair/...", goTools, judgeLines("coverage:", "    min: 10", "    min_delta: 0.0"))))

		first, firstRun := judgeAnswer(t, workspace, config)
		require.Equal(t, 0, firstRun.ExitCode, "stdout: %s\nstderr: %s", firstRun.Stdout, firstRun.Stderr)
		require.NotNil(t, judgeOnly(t, first).CoveragePercent)
		require.Equal(t, 100.0, *judgeOnly(t, first).CoveragePercent)

		changedFile(t, workspace, "pair/pair_test.go", judgeCoverageTest("pair"))
		lower, lowerRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, lowerRun.ExitCode, "stdout: %s\nstderr: %s", lowerRun.Stdout, lowerRun.Stderr)
		project := judgeOnly(t, lower)
		require.NotNil(t, project.CoveragePercent)
		assert.Equal(t, 50.0, *project.CoveragePercent, "far above the minimum of 10 %")
		assert.Equal(t, "failed", project.ruling("coverage").State)
		assert.Equal(t, "coverage delta -50.0% (min 0.0%)", project.ruling("coverage").Detail)
	})

	t.Run("quality-gate-15 and quality-gate-30 a change that has nothing to compare with is shown as not compared, not as failed", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gate := judgeLines("findings:", "    max_error: 0", "    min_resolved: 1", "coverage:", "    min: 0", "    min_delta: 0.0")
		config := declared(t, "gate15", declaration(judgeProject("gate15", "//clean/...", goTools, gate)))

		seeding, seedingRun := judgeAnswer(t, workspace, config)
		require.Equal(t, 0, seedingRun.ExitCode, "stdout: %s\nstderr: %s", seedingRun.Stdout, seedingRun.Stderr)
		require.Equal(t, "pass", judgeOnly(t, seeding).Verdict)

		known, knownRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		assert.Equal(t, 1, knownRun.ExitCode, "with the baseline the rule can say that nothing was resolved\nstdout: %s", knownRun.Stdout)
		assert.Equal(t, "failed", judgeOnly(t, known).ruling("code_quality").State)
		assert.Equal(t, "resolved 0 (min 1)", judgeOnly(t, known).ruling("code_quality").Detail)
		assert.Equal(t, "passed", judgeOnly(t, known).ruling("coverage").State)

		baseline := filepath.Join(workspace, ".gavel", "baseline", "gate15")
		require.FileExists(t, filepath.Join(baseline, "coverage"))
		require.FileExists(t, filepath.Join(baseline, "coverage.json"))
		require.NoError(t, os.Remove(filepath.Join(baseline, "coverage")))
		require.NoError(t, os.Remove(filepath.Join(baseline, "coverage.json")))
		noCoverage, noCoverageRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, noCoverageRun.ExitCode, "stdout: %s", noCoverageRun.Stdout)
		assert.Equal(t, "incomplete", judgeOnly(t, noCoverage).ruling("coverage").State)
		assert.Contains(t, judgeOnly(t, noCoverage).ruling("coverage").Detail, "coverage change not compared")

		require.NoError(t, os.RemoveAll(baseline))
		nothing, nothingRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, nothingRun.ExitCode, "stdout: %s\nstderr: %s", nothingRun.Stdout, nothingRun.Stderr)
		project := judgeOnly(t, nothing)
		assert.Equal(t, "pass", project.Verdict)
		assert.Equal(t, "incomplete", project.ruling("code_quality").State)
		assert.Contains(t, project.ruling("code_quality").Detail, "resolved count not compared")
		assert.Equal(t, "incomplete", project.ruling("coverage").State)
		assert.Contains(t, project.ruling("coverage").Detail, "not compared")
	})

	t.Run("quality-gate-16, quality-gate-17 and quality-gate-27 which lines count for new_code_coverage", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "group/keep", judgeCleanSource("keep"), judgeCleanTest("keep"))
		judgeRepository(t, workspace)
		judgeGit(t, workspace, "checkout", "-q", "-b", "feature")
		demanding := declared(t, "gate16", declaration(judgeProject("gate16", "//group/...", goTools, judgeLines("new_code_coverage:", "    min: 80"))))
		everything := declared(t, "gate27", declaration(judgeProject("gate16", "//group/...", goTools, judgeLines("new_code_coverage:", "    min: 100"))))
		freshBuild := judgeSceneBuild("group/fresh", []string{"fresh.go"}, false)
		freshSource := "// Package fresh is new.\npackage fresh\n\n// Add adds.\nfunc Add(a, b int) int { return a + b }\n"
		judgedHere := func(config string) judgePromiseProject {
			t.Helper()
			answer, run := judgeAnswer(t, workspace, config, "--no-baseline-update")
			t.Logf("exit %d", run.ExitCode)
			return judgeOnly(t, answer)
		}

		nothingChanged := judgedHere(demanding)
		assert.Equal(t, "pass", nothingChanged.Verdict)
		assert.Equal(t, "passed", nothingChanged.ruling("new_code_coverage").State)

		createdFile(t, workspace, "group/fresh/BUILD.bazel", freshBuild)
		createdFile(t, workspace, "group/fresh/fresh.go", freshSource)
		require.Contains(t, judgeGit(t, workspace, "status", "--short"), "?? group/fresh/")
		uncommitted := judgedHere(demanding)
		assert.Equal(t, "fail", uncommitted.Verdict, "the file is not added to git and has no commit of its own")
		assert.Equal(t, "failed", uncommitted.ruling("new_code_coverage").State)
		assert.Equal(t, "0.0% new code coverage (min 80.0%); new lines not covered in: group/fresh/fresh.go", uncommitted.ruling("new_code_coverage").Detail)

		require.NoError(t, os.RemoveAll(filepath.Join(workspace, "group", "fresh")))
		createdFile(t, workspace, "group/keep/README.md", "Only words.\n")
		changedFile(t, workspace, "group/keep/keep.go", strings.Replace(judgeCleanSource("keep"), "Add returns the sum of a and b.", "Add returns the sum of a and b, and nothing else.", 1))
		judgeGit(t, workspace, "add", "-A")
		judgeGit(t, workspace, "commit", "-q", "-m", "words")
		onlyWords := judgedHere(everything)
		assert.Equal(t, "pass", onlyWords.Verdict, "a change of a README and of a comment has no line of code")
		assert.Equal(t, "passed", onlyWords.ruling("new_code_coverage").State)

		createdFile(t, workspace, "group/fresh/BUILD.bazel", freshBuild)
		createdFile(t, workspace, "group/fresh/fresh.go", freshSource)
		judgeGit(t, workspace, "add", "-A")
		judgeGit(t, workspace, "commit", "-q", "-m", "fresh")
		committed := judgedHere(demanding)
		assert.Equal(t, "fail", committed.Verdict)
		assert.Equal(t, "0.0% new code coverage (min 80.0%); new lines not covered in: group/fresh/fresh.go", committed.ruling("new_code_coverage").Detail)
	})

	t.Run("quality-gate-18 when the default branch cannot be found new_code_coverage fails", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "group/keep", judgeCleanSource("keep"), judgeCleanTest("keep"))
		judgeRepository(t, workspace)
		judgeGit(t, workspace, "checkout", "-q", "-b", "feature")
		config := declared(t, "gate18", declaration(judgeProject("gate18", "//group/...", goTools, judgeLines("new_code_coverage:", "    min: 80"))))

		withDefault, withDefaultRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, withDefaultRun.ExitCode, "stdout: %s\nstderr: %s", withDefaultRun.Stdout, withDefaultRun.Stderr)
		require.Equal(t, "passed", judgeOnly(t, withDefault).ruling("new_code_coverage").State)

		judgeGit(t, workspace, "branch", "-q", "-D", "main")
		without, withoutRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, withoutRun.ExitCode, "stdout: %s\nstderr: %s", withoutRun.Stdout, withoutRun.Stderr)
		project := judgeOnly(t, without)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("new_code_coverage").State)
		assert.Contains(t, project.ruling("new_code_coverage").Detail, "coverage was not measured: the lines changed since the default branch could not be determined")
	})

	t.Run("quality-gate-19 and quality-gate-28 a new architecture violation fails the rule, and one violation that several files break counts once", func(t *testing.T) {
		workspace := usableWorkspace(t)
		createdFile(t, workspace, "internal/domain/leak/BUILD.bazel", judgeSceneBuild("internal/domain/leak", []string{"first.go", "second.go"}, false, "//internal/infrastructure/persistence"))
		createdFile(t, workspace, "internal/domain/leak/first.go", gateImporting("leak", "internal/infrastructure/persistence"))
		createdFile(t, workspace, "internal/domain/leak/second.go", "package leak\n")
		strict := declared(t, "gate19-strict", declaration(judgeProject("gate19", "//internal/domain/leak/...", "go: [archtest]", judgeLines("architecture_violations:", "    max: 0"))))
		lenient := declared(t, "gate19-lenient", declaration(judgeProject("gate19", "//internal/domain/leak/...", "go: [archtest]", judgeLines("architecture_violations:", "    max: 1"))))

		one, oneRun := judgeAnswer(t, workspace, strict, "--no-baseline-update")

		assert.Equal(t, 1, oneRun.ExitCode, "stdout: %s\nstderr: %s", oneRun.Stdout, oneRun.Stderr)
		project := judgeOnly(t, one)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("architecture").State)
		assert.Equal(t, "1 violations (max 0)", project.ruling("architecture").Detail)
		require.Len(t, project.Violations, 1)
		assert.Equal(t, "internal/domain/leak", project.Violations[0].SourcePkg)
		assert.Equal(t, "internal/infrastructure/persistence", project.Violations[0].TargetPkg)

		changedFile(t, workspace, "internal/domain/leak/second.go", gateImporting("leak", "internal/infrastructure/persistence"))
		two, twoRun := judgeAnswer(t, workspace, lenient, "--no-baseline-update")

		assert.Equal(t, 0, twoRun.ExitCode, "stdout: %s\nstderr: %s", twoRun.Stdout, twoRun.Stderr)
		both := judgeOnly(t, two)
		assert.Equal(t, "pass", both.Verdict)
		assert.Equal(t, "passed", both.ruling("architecture").State)
		require.NotNil(t, both.ViolationsCount)
		assert.Equal(t, 1, *both.ViolationsCount, "the same violation of two files counts once")
		require.Len(t, both.Violations, 2)
		listed := both.Violations[0].Message + both.Violations[1].Message
		assert.Contains(t, listed, "internal/domain/leak/first.go")
		assert.Contains(t, listed, "internal/domain/leak/second.go")
	})

	t.Run("quality-gate-20 the same finding reported with two severities counts once, with the worst", func(t *testing.T) {
		workspace := usableWorkspace(t)
		gateRepeatScene(t, workspace)
		gate := judgeLines("findings:", "    max_error: 0", "    max_warning: 5")
		open := judgeLines("findings:", "    max_error: 100000", "    max_warning: 100000", "    max_note: 100000")
		project := func(name, rules string) string {
			return declared(t, name, declaration(judgeProject(name, "//clean/...", goTools, rules, gateBridgeLines...)))
		}
		severities := func(project judgePromiseProject) []string {
			var found []string
			for _, reported := range project.Findings {
				found = append(found, reported.Severity)
			}
			return found
		}

		repeated := map[string]string{
			"warning then error":           "warning dup ; error dup",
			"error then warning":           "error dup ; warning dup",
			"note then warning then error": "note dup ; warning dup ; error dup",
		}
		position := 0
		for name, markers := range repeated {
			position++
			scene := fmt.Sprintf("gate20r%d", position)
			changedFile(t, workspace, "clean/clean.go", gateMarkedSource(markers))

			answer, run := judgeAnswer(t, workspace, project(scene, gate), "--no-baseline-update")
			assert.Equal(t, 1, run.ExitCode, "%s\nstdout: %s\nstderr: %s", name, run.Stdout, run.Stderr)
			judged := judgeOnly(t, answer)
			assert.Equal(t, "fail", judged.Verdict, name)
			assert.Equal(t, "1 error (max 0)", judged.ruling("code_quality").Detail, name)
			require.NotNil(t, judged.FindingsCount, name)
			assert.Equal(t, 1, *judged.FindingsCount, name)
			assert.Equal(t, []string{"error"}, severities(judged), name)

			saved, savedRun := judgeAnswer(t, workspace, project(scene+"b", open))
			require.Equal(t, 0, savedRun.ExitCode, "%s\nstdout: %s\nstderr: %s", name, savedRun.Stdout, savedRun.Stderr)
			assert.Len(t, fingerprintsIn(baselineFilesOf(t, workspace, scene+"b")["findings"]), 1, "%s: the baseline that is saved holds it once", name)
			assert.Equal(t, 1, *judgeOnly(t, saved).FindingsCount, name)
		}

		controls := map[string]struct {
			markers  []string
			severity []string
		}{
			"two equal lines of one file":   {[]string{"warning same", "warning same"}, []string{"warning", "warning"}},
			"two columns of one line":       {[]string{"warning:2 dup ; warning:9 dup"}, []string{"warning", "warning"}},
			"two messages in one place":     {[]string{"warning first ; warning second"}, []string{"warning", "warning"}},
			"two severities in two columns": {[]string{"warning:2 dup ; error:9 dup"}, []string{"error", "warning"}},
		}
		position = 0
		for name, control := range controls {
			position++
			scene := fmt.Sprintf("gate20c%d", position)
			changedFile(t, workspace, "clean/clean.go", gateMarkedSource(control.markers...))

			answer, run := judgeAnswer(t, workspace, project(scene, open), "--no-baseline-update")
			assert.Equal(t, 0, run.ExitCode, "%s\nstdout: %s\nstderr: %s", name, run.Stdout, run.Stderr)
			judged := judgeOnly(t, answer)
			require.NotNil(t, judged.FindingsCount, name)
			assert.Equal(t, 2, *judged.FindingsCount, name)
			assert.ElementsMatch(t, control.severity, severities(judged), name)

			judgeAnswer(t, workspace, project(scene, open))
			assert.Len(t, fingerprintsIn(baselineFilesOf(t, workspace, scene)["findings"]), 2, "%s: the baseline holds both", name)
		}
	})

	t.Run("quality-gate-21 and quality-gate-23 accepted findings do not count as new, and a run that failed counts none as resolved", func(t *testing.T) {
		workspace := usableWorkspace(t)
		changedFile(t, workspace, "clean/clean.go", judgeTenErrorsSource())
		open := declared(t, "gate21-open", declaration(judgeProject("gate21", "//clean/...", goTools, judgeLines("findings:", "    max_error: 100000"))))
		strict := declared(t, "gate21-strict", declaration(judgeProject("gate21", "//clean/...", goTools, judgeLines("findings:", "    max_error: 0"))))
		resolving := declared(t, "gate21-resolving", declaration(judgeProject("gate21", "//clean/...", goTools, judgeLines("findings:", "    max_error: 100000", "    min_resolved: 1"))))

		seeding := judgeWith(t, workspace, open)
		require.Equal(t, 0, seeding.ExitCode, "stdout: %s\nstderr: %s", seeding.Stdout, seeding.Stderr)
		accepted := baselineFilesOf(t, workspace, "gate21")
		require.Len(t, fingerprintsIn(accepted["findings"]), 10)

		unchanged, unchangedRun := judgeAnswer(t, workspace, strict, "--no-baseline-update")
		assert.Equal(t, 0, unchangedRun.ExitCode, "stdout: %s\nstderr: %s", unchangedRun.Stdout, unchangedRun.Stderr)
		assert.Equal(t, "pass", judgeOnly(t, unchanged).Verdict)
		require.NotNil(t, judgeOnly(t, unchanged).Delta)
		assert.Equal(t, 0, judgeOnly(t, unchanged).Delta.NewCount)
		assert.Equal(t, 10, judgeOnly(t, unchanged).Delta.ExistingCount)

		changedFile(t, workspace, "clean/clean.go", cleanPackageSource)
		fixed, fixedRun := judgeAnswer(t, workspace, resolving, "--no-baseline-update")
		assert.Equal(t, 0, fixedRun.ExitCode, "stdout: %s\nstderr: %s", fixedRun.Stdout, fixedRun.Stderr)
		require.NotNil(t, judgeOnly(t, fixed).Delta)
		require.NotNil(t, judgeOnly(t, fixed).Delta.FixedCount)
		assert.Equal(t, 10, *judgeOnly(t, fixed).Delta.FixedCount)
		assert.Equal(t, "passed", judgeOnly(t, fixed).ruling("code_quality").State)

		changedFile(t, workspace, "clean/clean.go", sourceThatDoesNotCompile)
		broken, brokenRun := judgeAnswer(t, workspace, resolving)

		assert.Equal(t, 1, brokenRun.ExitCode, "stdout: %s\nstderr: %s", brokenRun.Stdout, brokenRun.Stderr)
		project := judgeOnly(t, broken)
		assert.Equal(t, "fail", project.Verdict)
		assert.Equal(t, "failed", project.ruling("code_quality").State)
		require.NotNil(t, project.Delta)
		assert.Nil(t, project.Delta.FixedCount, "what was fixed is not known, not ten")
		assert.Equal(t, "the analysis is incomplete", project.Delta.FixedUnknownBecause)
		assert.Equal(t, accepted, baselineFilesOf(t, workspace, "gate21"))
	})

	t.Run("quality-gate-22 a rule that the run did not evaluate is shown as not evaluated", func(t *testing.T) {
		workspace := usableWorkspace(t)
		config := declared(t, "gate22", declaration(judgeProject("gate22", "//clean/...", goTools, judgeLines("findings:", "    max_error: 0", "coverage:", "    min: 80"))))

		judged, judgedRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		require.Equal(t, 0, judgedRun.ExitCode, "stdout: %s\nstderr: %s", judgedRun.Stdout, judgedRun.Stderr)
		require.True(t, judgeOnly(t, judged).ruling("coverage").Evaluated)
		require.Equal(t, "passed", judgeOnly(t, judged).ruling("coverage").State)

		linted, lintedRun := lintAnswer(t, workspace, config, "--no-baseline-update")
		asText := lintWith(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 0, lintedRun.ExitCode, "stdout: %s\nstderr: %s", lintedRun.Stdout, lintedRun.Stderr)
		coverage := onlyProject(t, linted).ruling("coverage")
		assert.False(t, coverage.Evaluated)
		assert.Equal(t, "not_evaluated", coverage.State)
		assert.Contains(t, asText.Stdout, "coverage: NOT EVALUATED")
		assert.NotContains(t, asText.Stdout, "coverage: PASS")
	})

	t.Run("quality-gate-24 what is in exclude counts for no rule", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "group/dep", judgeErrorSource("dep"), "")
		createdFile(t, workspace, "group/user/BUILD.bazel", judgeSceneBuild("group/user", []string{"user.go"}, false, "//group/dep"))
		createdFile(t, workspace, "group/user/user.go", "// Package user uses dep.\npackage user\n\nimport \""+judgeSceneModule+"group/dep\"\n\n// Use adds with dep.\nfunc Use(a, b int) int { return dep.Add(a, b) }\n")
		plain := declared(t, "gate24-plain", declaration(judgeProject("gate24", "//group/...", goTools, strictFindingsGate)))
		excluding := declared(t, "gate24-excluding", declaration(judgeProject("gate24", "//group/...", goTools, strictFindingsGate, "exclude:", `  - "//group/dep/..."`)))

		counted, countedRun := judgeAnswer(t, workspace, plain, "--no-baseline-update")
		left, leftRun := judgeAnswer(t, workspace, excluding, "--no-baseline-update")

		assert.Equal(t, 1, countedRun.ExitCode, "stdout: %s\nstderr: %s", countedRun.Stdout, countedRun.Stderr)
		assert.Equal(t, []string{"group/dep/dep.go:8"}, judgeOnly(t, counted).findingLocations())
		assert.Equal(t, 0, leftRun.ExitCode, "stdout: %s\nstderr: %s", leftRun.Stdout, leftRun.Stderr)
		assert.Equal(t, "pass", judgeOnly(t, left).Verdict)
		assert.Empty(t, judgeOnly(t, left).Findings)
	})

	t.Run("quality-gate-25 a coverage rule that fails names the files with no covered line", func(t *testing.T) {
		workspace := usableWorkspace(t)
		judgeScenePackage(t, workspace, "group/keep", judgeCleanSource("keep"), judgeCleanTest("keep"))
		createdFile(t, workspace, "group/gx/BUILD.bazel", judgeSceneBuild("group/gx", []string{"g1.go", "g2.go"}, false))
		for position := 1; position <= 5; position++ {
			createdFile(t, workspace, filepath.Join("group", "gx", "g"+string(rune('0'+position))+".go"),
				"// Package gx has files no test runs.\npackage gx\n\n// F is never called.\nfunc F"+string(rune('0'+position))+"() int {\n"+judgeStatements(2)+"}\n")
		}
		config := declared(t, "gate25", declaration(judgeProject("gate25", "//group/...", goTools, judgeLines("coverage:", "    min: 99"))))

		two, twoRun := judgeAnswer(t, workspace, config, "--no-baseline-update")
		changedFile(t, workspace, "group/gx/BUILD.bazel", judgeSceneBuild("group/gx", []string{"g1.go", "g2.go", "g3.go", "g4.go", "g5.go"}, false))
		five, fiveRun := judgeAnswer(t, workspace, config, "--no-baseline-update")

		assert.Equal(t, 1, twoRun.ExitCode, "stdout: %s\nstderr: %s", twoRun.Stdout, twoRun.Stderr)
		assert.Contains(t, judgeOnly(t, two).ruling("coverage").Detail, "no coverage was recorded for: group/gx/g1.go, group/gx/g2.go")
		assert.NotContains(t, judgeOnly(t, two).ruling("coverage").Detail, "more")
		assert.Equal(t, 1, fiveRun.ExitCode, "stdout: %s\nstderr: %s", fiveRun.Stdout, fiveRun.Stderr)
		assert.Contains(t, judgeOnly(t, five).ruling("coverage").Detail, "no coverage was recorded for: group/gx/g1.go, group/gx/g2.go, group/gx/g3.go and 2 more")
	})

	t.Run("quality-gate-29 with a server, fewer resolved findings than min_resolved fails the rule", func(t *testing.T) {
		server := startLintServer(t)
		workspace := usableWorkspace(t)
		changedFile(t, workspace, "clean/clean.go", judgeTenErrorsSource())
		config := declared(t, "gate29", declaration(judgeProject("gate29", "//clean/...", goTools, strictFindingsGate)))
		server.hasProject(t, "gate29", `{"rules":[{"subtype":"code_quality","min_resolved":1,"strategy":{"type":"count_by_severity","count_by_severity":{"max_error":1000000,"max_warning":1000000,"max_note":1000000}}}]}`)
		onBranch := func(branch, commit string) (judgePromiseProject, gavelResult) {
			t.Helper()
			answer, run := judgeAnswer(t, workspace, config, append(server.flags(), "--branch="+branch, "--commit="+commit)...)
			return judgeOnly(t, answer), run
		}

		_, mainRun := onBranch("main", "m1")
		require.Equal(t, 0, mainRun.ExitCode, "stdout: %s\nstderr: %s", mainRun.Stdout, mainRun.Stderr)

		none, noneRun := onBranch("feature", "f1")
		assert.Equal(t, 1, noneRun.ExitCode, "stdout: %s\nstderr: %s", noneRun.Stdout, noneRun.Stderr)
		assert.Equal(t, "server", none.GateFrom)
		assert.Equal(t, "failed", none.ruling("code_quality").State)
		assert.Equal(t, "resolved 0 (min 1)", none.ruling("code_quality").Detail)

		changedFile(t, workspace, "clean/clean.go", strings.Replace(judgeTenErrorsSource(), "\tos.Remove(\"x\")\n", "", 1))
		one, oneRun := onBranch("feature", "f2")

		assert.Equal(t, 0, oneRun.ExitCode, "stdout: %s\nstderr: %s", oneRun.Stdout, oneRun.Stderr)
		assert.Equal(t, "pass", one.Verdict)
		assert.Equal(t, "passed", one.ruling("code_quality").State)
	})
}
