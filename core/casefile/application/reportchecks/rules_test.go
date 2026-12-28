package reportchecks_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/core/casefile/application/reportchecks"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
)

func TestConclusionOf(t *testing.T) {
	cases := map[string]struct {
		verdicts   []storedverdicts.Verdict
		unreadable []string
		want       string
	}{
		"every project passes":                 {[]storedverdicts.Verdict{passed("core", "c"), passed("cli", "c")}, nil, reportchecks.ConclusionSuccess},
		"any project fails":                    {[]storedverdicts.Verdict{passed("core", "c"), failed("web", "c")}, nil, reportchecks.ConclusionFailure},
		"a verdict that is not an approval":    {[]storedverdicts.Verdict{passed("core", "c"), {Name: "weird", Outcome: "error"}}, nil, reportchecks.ConclusionFailure},
		"a verdict that could not be read":     {[]storedverdicts.Verdict{passed("core", "c")}, []string{"web"}, reportchecks.ConclusionFailure},
		"nothing judged and nothing unread":    {nil, nil, reportchecks.ConclusionSuccess},
		"only a verdict that cannot be read":   {nil, []string{"web"}, reportchecks.ConclusionFailure},
		"an empty outcome does not approve":    {[]storedverdicts.Verdict{{Name: "core"}}, nil, reportchecks.ConclusionFailure},
		"an unreadable one beside a failing":   {[]storedverdicts.Verdict{failed("core", "c")}, []string{"web"}, reportchecks.ConclusionFailure},
		"an unreadable one beside a passing":   {[]storedverdicts.Verdict{passed("core", "c")}, []string{"web", "api"}, reportchecks.ConclusionFailure},
		"a single passing project":             {[]storedverdicts.Verdict{passed("core", "c")}, nil, reportchecks.ConclusionSuccess},
		"a pass written in another case fails": {[]storedverdicts.Verdict{{Name: "core", Outcome: "PASS"}}, nil, reportchecks.ConclusionFailure},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, each.want, reportchecks.ConclusionOf(each.verdicts, each.unreadable))
		})
	}
}

func TestOfTheNewestRun(t *testing.T) {
	startedAfter := func(offset time.Duration, name, commit string) storedverdicts.Verdict {
		return storedverdicts.Verdict{Name: name, Outcome: "pass", CommitSHA: commit, StartedAt: morning.Add(offset)}
	}
	names := func(verdicts []storedverdicts.Verdict) []string {
		out := make([]string, 0, len(verdicts))
		for _, each := range verdicts {
			out = append(out, each.Name)
		}
		return out
	}

	assert.Equal(t, []string{"core", "cli"}, names(reportchecks.OfTheNewestRun([]storedverdicts.Verdict{
		startedAfter(-time.Hour, "old", "c0"), startedAfter(0, "core", "c1"), startedAfter(7*time.Second, "cli", "c1"),
	})), "every project of the commit of the newest start, none of the earlier runs")
	assert.Equal(t, []string{"a", "b"}, names(reportchecks.OfTheNewestRun([]storedverdicts.Verdict{startedAfter(0, "a", "c1"), startedAfter(0, "b", "c1")})))
	assert.Equal(t, []string{"first"}, names(reportchecks.OfTheNewestRun([]storedverdicts.Verdict{startedAfter(0, "first", "c1"), startedAfter(0, "second", "c2")})), "a tie keeps the first")
	assert.Equal(t, []string{"a"}, names(reportchecks.OfTheNewestRun([]storedverdicts.Verdict{{Name: "a", CommitSHA: "c1"}, {Name: "b", CommitSHA: "c2"}})), "verdicts without a start keep the commit of the first")
	assert.Empty(t, reportchecks.OfTheNewestRun(nil))
}

func TestOfTheProject(t *testing.T) {
	verdicts := []storedverdicts.Verdict{passed("core", "c"), failed("web", "c"), passed("payments/api", "c")}

	assert.Equal(t, []storedverdicts.Verdict{failed("web", "c")}, reportchecks.OfTheProject(verdicts, "web"))
	assert.Equal(t, []storedverdicts.Verdict{passed("payments/api", "c")}, reportchecks.OfTheProject(verdicts, "payments/api"))
	assert.Empty(t, reportchecks.OfTheProject(verdicts, "ghost"))
}
