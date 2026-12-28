package judgeworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func TestBranchToCompareWith(t *testing.T) {
	cases := map[string]struct {
		prepared      string
		defaultBranch string
		want          string
	}{
		"the baseline names the branch it was compared with":                 {prepared: "release", defaultBranch: "main", want: "release"},
		"the baseline names none, the default branch of the project is used": {prepared: "", defaultBranch: "main", want: "main"},
		"neither names one": {prepared: "", defaultBranch: "", want: ""},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.want, judgeworkspace.BranchToCompareWith(each.prepared, each.defaultBranch))
		})
	}
}

func TestFilesPullRequestFromACheckoutWithoutABranch(t *testing.T) {
	cases := map[string]struct {
		sent      bool
		requested string
		resolved  string
		want      bool
	}{
		"sent, no branch given, detached checkout": {sent: true, resolved: "HEAD", want: true},
		"judged here, detached checkout":           {sent: false, resolved: "HEAD", want: false},
		"sent, the branch was given by hand":       {sent: true, requested: "feature", resolved: "feature", want: false},
		"sent, the branch was given as HEAD":       {sent: true, requested: "HEAD", resolved: "HEAD", want: false},
		"sent, the checkout is on a branch":        {sent: true, resolved: "main", want: false},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.want, judgeworkspace.PullRequestHasNoBranch(each.sent, each.requested, each.resolved))
		})
	}
}

func TestStoresTheVerdictOfARun(t *testing.T) {
	assert.True(t, judgeworkspace.StoresVerdict(false, false), "a full run keeps what gavel report reads")
	assert.False(t, judgeworkspace.StoresVerdict(true, false), "a findings-only run has no verdict to keep")
	assert.False(t, judgeworkspace.StoresVerdict(false, true), "a dry run writes nothing")
}

func resultOf(verdicts ...string) judgeworkspace.Result {
	var result judgeworkspace.Result
	for _, verdict := range verdicts {
		result.Projects = append(result.Projects, judgeworkspace.ProjectResult{Verdict: verdict})
	}
	return result
}

func TestHasFailedVerdict_NoResults(t *testing.T) {
	assert.False(t, judgeworkspace.Result{}.Unapproved())
}

func TestHasFailedVerdict_AllPass(t *testing.T) {
	assert.False(t, resultOf("pass", "pass").Unapproved())
}

func TestHasFailedVerdict_AnOutcomeThatIsNotPassDoesNotApprove(t *testing.T) {
	for _, outcome := range []string{"warning", "", "unknown"} {
		assert.True(t, resultOf("pass", outcome).Unapproved(), outcome)
	}
}

func TestHasFailedVerdict_OneFails(t *testing.T) {
	assert.True(t, resultOf("pass", "fail").Unapproved())
}
