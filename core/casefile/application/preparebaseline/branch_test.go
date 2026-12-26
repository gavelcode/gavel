package preparebaseline_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
)

func TestExecuteComparesWithTheDefaultBranchOfTheServer(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		branches:  map[string]string{"core": "trunk"},
		baselines: map[string]*preparebaseline.RemoteBaseline{"core": {Fingerprints: filedAsQuality("fp-1"), HasPrevious: true}},
	}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "trunk", result.Baselines[0].Branch)
}

func TestExecuteStagesTheBaselineUnderTheDeclaredBranchWhateverTheServerSays(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		branches:  map[string]string{"core": "trunk"},
		baselines: map[string]*preparebaseline.RemoteBaseline{"core": {Fingerprints: filedAsQuality("fp-1"), HasPrevious: true}},
	}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, testProjectID, "main")
	assert.Equal(t, []string{"fp-1"}, stored.Standing().Fingerprints())
}

func TestExecuteComparesWithTheDeclaredBranchWhenThereIsNoServer(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	handler := preparebaseline.NewHandler(baselines)

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "main", result.Baselines[0].Branch)
}

func TestExecuteComparesWithTheDeclaredBranchWhenTheServerDoesNotKnowTheProject(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "main", result.Baselines[0].Branch)
}

func TestExecuteFailsWhenTheDefaultBranchOfTheServerCannotBeKnown(t *testing.T) {
	cause := errors.New("status 503")
	for name, options := range map[string][]preparebaseline.HandlerOption{
		"delegated":     {preparebaseline.WithOnlyTheServerBaseline()},
		"not delegated": {preparebaseline.WithOnlyTheServerBaseline(), preparebaseline.WithFailWhenTheServerBaselineIsUnreadable()},
	} {
		t.Run(name, func(t *testing.T) {
			fetcher := &fakeFetcher{branchErr: map[string]error{"core": cause}}
			handler := preparebaseline.NewHandler(casefiletest.NewBaselines(), append(options, preparebaseline.WithFetcher(fetcher))...)

			_, err := handler.Execute(context.Background(), command(t, "core"))

			require.ErrorIs(t, err, cause)
			assert.Contains(t, err.Error(), "core")
		})
	}
}

func TestExecuteFailsWhenTheServerAnswersABranchThatIsNotOne(t *testing.T) {
	fetcher := &fakeFetcher{branches: map[string]string{"core": "  "}}
	handler := preparebaseline.NewHandler(casefiletest.NewBaselines(), preparebaseline.WithFetcher(fetcher))

	_, err := handler.Execute(context.Background(), command(t, "core"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "core")
}

func TestExecuteAsksOnlyTheBranchWhenTheRunGoesOnWithoutABaseline(t *testing.T) {
	baselines := casefiletest.NewBaselines()
	fetcher := &fakeFetcher{
		branches:  map[string]string{"core": "trunk"},
		baselines: map[string]*preparebaseline.RemoteBaseline{"core": {Fingerprints: filedAsQuality("fp-1"), HasPrevious: true}},
	}
	handler := preparebaseline.NewHandler(baselines, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheComparedBranch())

	result, err := handler.Execute(context.Background(), command(t, "core"))

	require.NoError(t, err)
	assert.Equal(t, "trunk", result.Baselines[0].Branch)
	assert.False(t, result.Baselines[0].HasPrevious)
	assert.False(t, casefiletest.HasBaseline(t, baselines, testTenant, testProjectID, "main"), "no baseline is staged for a run that goes on without one")
}
