package collectevidence_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/infrastructure/sarif"
)

type recordingBatcher struct {
	events []string
	plans  []collectevidence.CollectionPlan
}

func (b *recordingBatcher) Begin(plan collectevidence.CollectionPlan) func() {
	b.events = append(b.events, "begin")
	b.plans = append(b.plans, plan)
	return func() { b.events = append(b.events, "end") }
}

type eventFindings struct{ batcher *recordingBatcher }

func (f *eventFindings) CollectFindings(_ context.Context, _ string, _ []string, _ map[string][]string, _ []string) (collectevidence.FindingsRun, error) {
	f.batcher.events = append(f.batcher.events, "findings")
	return collectevidence.FindingsRun{}, nil
}

func batchCoverageOptions() collectevidence.CoverageOptions {
	return collectevidence.CoverageOptions{TestSizeFilters: "small,large", TestTagFilters: "-slow", InstrumentationFilter: "//app/..."}
}

func TestExecute_TheAnnouncedPlanCarriesTheFilterThatTheCoverageRunWillUse(t *testing.T) {
	batcher := &recordingBatcher{}
	handler := collectevidence.NewHandler(
		&eventFindings{batcher: batcher}, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}), nil, nil, collectevidence.WithBatcher(batcher))
	cmd, err := collectevidence.NewCommand("/ws", "//app/...", "app", "main", nil, false,
		collectevidence.WithExcludePatterns([]string{"//app/gen/..."}))
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	require.Len(t, batcher.plans, 1)
	assert.Equal(t, `^//app[/:],-^//app/gen[/:]`, batcher.plans[0].Coverage.InstrumentationFilter)
}

func batchCommand(t *testing.T, quick bool) collectevidence.Command {
	t.Helper()
	cmd, err := collectevidence.NewCommand("/ws", "//app/...", "app", "main", nil, quick,
		collectevidence.WithExcludePatterns([]string{"//app/gen/..."}),
		collectevidence.WithToolSelection(map[string][]string{"go": {"golangci-lint"}}),
		collectevidence.WithBridges([]collectevidence.BridgeSpec{bridgeSpec()}),
		collectevidence.WithBazelConfigs([]string{"ci"}),
		collectevidence.WithCoverageOptions(batchCoverageOptions()))
	require.NoError(t, err)
	return cmd
}

func TestExecute_FullRunAnnouncesThePlanBeforeAnyCollectorAndEndsAfterThem(t *testing.T) {
	batcher := &recordingBatcher{}
	handler := collectevidence.NewHandler(
		&eventFindings{batcher: batcher}, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}), nil, nil, collectevidence.WithBatcher(batcher))

	_, err := handler.Execute(context.Background(), batchCommand(t, false))

	require.NoError(t, err)
	assert.Equal(t, []string{"begin", "findings", "end"}, batcher.events)
	require.Len(t, batcher.plans, 1)
	assert.Equal(t, collectevidence.CollectionPlan{
		Workspace:     "/ws",
		Targets:       []string{"//app/...", "-//app/gen/..."},
		ToolSelection: map[string][]string{"go": {"golangci-lint"}},
		Bridges:       []collectevidence.BridgeSpec{bridgeSpec()},
		BazelConfigs:  []string{"ci"},
		Coverage:      batchCoverageOptions(),
	}, batcher.plans[0])
}

func TestExecute_QuickRunAnnouncesThePlanSoItsCollectorsShareOneBuild(t *testing.T) {
	batcher := &recordingBatcher{}
	handler := collectevidence.NewHandler(
		&eventFindings{batcher: batcher}, &fakeCoverageCollector{}, &fakeArchCollector{},
		parsefind.NewHandler(map[string]parsefind.Parser{"sarif": sarif.NewParser()}), nil, nil, collectevidence.WithBatcher(batcher))

	_, err := handler.Execute(context.Background(), batchCommand(t, true))

	require.NoError(t, err)
	assert.Equal(t, []string{"begin", "findings", "end"}, batcher.events)
}

func TestExecute_FullRunWithoutABatcherStillWorks(t *testing.T) {
	handler := newHandlerWith(&fakeFindingsCollector{})

	_, err := handler.Execute(context.Background(), batchCommand(t, false))

	require.NoError(t, err)
}
