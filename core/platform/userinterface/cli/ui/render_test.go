package ui_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/platform/userinterface/cli/ui"
)

func TestHeaderContainsCommand(t *testing.T) {
	got := ui.Header("JUDGE")
	assert.Contains(t, got, "JUDGE")
}

func TestPhaseHeaderContainsNumberAndName(t *testing.T) {
	got := ui.PhaseHeader(1, 3, "CONFIG", "Writing configuration")
	assert.Contains(t, got, "1/3")
	assert.Contains(t, got, "CONFIG")
	assert.Contains(t, got, "Writing configuration")
}

func TestPhaseItemShowsStatusOK(t *testing.T) {
	got := ui.PhaseItem("gavel.bazelrc", "CREATED", true)
	assert.Contains(t, got, "gavel.bazelrc")
	assert.Contains(t, got, "CREATED")
}

func TestPhaseItemShowsStatusFail(t *testing.T) {
	got := ui.PhaseItem("config", "FAILED", false)
	assert.Contains(t, got, "config")
	assert.Contains(t, got, "FAILED")
}

func TestExistingConfigShowsPath(t *testing.T) {
	got := ui.ExistingConfig(".gavel/gavel.yaml", ".gavel/gavel.yaml")
	assert.Contains(t, got, "Config already exists: .gavel/gavel.yaml")
	assert.Contains(t, got, "Use --force to overwrite .gavel/gavel.yaml.")
}

func TestExistingConfigSaysWhenForceWritesAnotherFile(t *testing.T) {
	got := ui.ExistingConfig("gavel.yaml", ".gavel/gavel.yaml")
	assert.Contains(t, got, "--force writes .gavel/gavel.yaml, not gavel.yaml")
	assert.Contains(t, got, "--config=gavel.yaml")
}

func TestVerdictShowsConfigPath(t *testing.T) {
	got := ui.Verdict(".gavel/gavel.yaml")
	assert.Contains(t, got, ".gavel/gavel.yaml")
	assert.Contains(t, got, "SO ORDERED")
}

func TestTreeItem(t *testing.T) {
	got := ui.TreeItem("some detail")
	assert.Contains(t, got, "some detail")
	assert.Contains(t, got, "├─")
}

func TestTreeLastItem(t *testing.T) {
	got := ui.TreeLastItem("final item")
	assert.Contains(t, got, "final item")
	assert.Contains(t, got, "└─")
}

func TestTreeLastItemWithStatusOK(t *testing.T) {
	got := ui.TreeLastItemWithStatus("final check", "DONE", true)
	assert.Contains(t, got, "final check")
	assert.Contains(t, got, "DONE")
	assert.Contains(t, got, "└─")
}

func TestTreeLastItemWithStatusFail(t *testing.T) {
	got := ui.TreeLastItemWithStatus("final check", "ERROR", false)
	assert.Contains(t, got, "final check")
	assert.Contains(t, got, "ERROR")
}

func TestPhaseHeaderWithElapsed(t *testing.T) {
	got := ui.PhaseHeaderWithElapsed(2, 3, "BUILD", "Running aspects", "5s")
	assert.Contains(t, got, "2/3")
	assert.Contains(t, got, "BUILD")
	assert.Contains(t, got, "Running aspects")
	assert.Contains(t, got, "5s")
}
