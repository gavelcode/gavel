//go:build e2e

package e2e_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type corpusSearchResult struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	ProjectKey string `json:"project_key"`
	RunID      string `json:"case_file_id"`
}

func (c corpusCaller) search(t *testing.T, query string) []corpusSearchResult {
	t.Helper()
	var answer struct {
		Results []corpusSearchResult `json:"results"`
	}
	c.read(t, "/search?"+query, &answer)
	return answer.Results
}

func searchTitles(results []corpusSearchResult) []string {
	titles := make([]string, 0, len(results))
	for _, result := range results {
		titles = append(titles, result.Title)
	}
	return titles
}

func TestServer_SearchPromises(t *testing.T) {
	scene := startCorpusScene(t, "search_promises")
	boss := scene.boss

	t.Run("search-01", func(t *testing.T) {
		other := scene.otherOrganization(t, "orgb-search01")
		mine := boss.createProject(t, "payments-s01", true)
		theirs := other.createProject(t, "payments-s01", true)
		boss.record(t, mine.ID, corpusRun{commit: "s01-mine-commit", findings: []corpusFinding{}})
		other.record(t, theirs.ID, corpusRun{commit: "s01-theirs-commit", findings: []corpusFinding{newCorpusFinding("s01-a").at("secret/s01theirs.go", 1)}})

		mineFound := boss.search(t, "q=payments-s01")
		theirsFound := other.search(t, "q=payments-s01")
		require.Len(t, mineFound, 1)
		require.Len(t, theirsFound, 1)
		require.Equal(t, mine.ID, mineFound[0].ID)
		require.Equal(t, theirs.ID, theirsFound[0].ID)

		assert.Len(t, other.search(t, "q=s01-theirs-commit"), 1)
		assert.Len(t, other.search(t, "q=s01theirs"), 1)
		assert.Empty(t, boss.search(t, "q=s01-theirs-commit"))
		assert.Empty(t, boss.search(t, "q=s01theirs"))
		assert.Len(t, boss.search(t, "q=s01-mine-commit"), 1)
		assert.Empty(t, other.search(t, "q=s01-mine-commit"))
	})

	t.Run("search-02", func(t *testing.T) {
		project := boss.createProject(t, "s02-visible", true)
		require.Equal(t, []string{"s02-visible"}, searchTitles(boss.search(t, "q=s02-visible")))

		status, body := corpusCaller{api: scene.api}.send(t, http.MethodGet, "/search?q=s02-visible", "")

		assert.Equal(t, http.StatusUnauthorized, status)
		assert.NotContains(t, string(body), project.ID)
		assert.NotContains(t, string(body), "s02-visible")
	})

	t.Run("search-03", func(t *testing.T) {
		project := boss.createProject(t, "s03-visible", true)
		require.Equal(t, http.StatusOK, scene.mint(t, boss, "read").status(t, "/search?q=s03-visible"))

		status, body := scene.mint(t, boss, "ingest").send(t, http.MethodGet, "/search?q=s03-visible", "")

		assert.Equal(t, http.StatusForbidden, status)
		assert.NotContains(t, string(body), project.ID)
		assert.NotContains(t, string(body), "s03-visible")
	})

	t.Run("search-09", func(t *testing.T) {
		for _, key := range []string{"s09zebra-b", "s09zebra-a", "s09zebra-c"} {
			boss.createProject(t, key, true)
		}

		assert.Equal(t, []string{"s09zebra-a", "s09zebra-b", "s09zebra-c"}, searchTitles(boss.search(t, "q=s09zebra")))
	})

	t.Run("search-10", func(t *testing.T) {
		project := boss.createProject(t, "s10", true)
		boss.record(t, project.ID, corpusRun{commit: "n111111", branch: "s10branch", startedAt: corpusMoment(24 * time.Hour), findings: []corpusFinding{}})
		boss.record(t, project.ID, corpusRun{commit: "o222222", branch: "s10branch", startedAt: corpusMoment(48 * time.Hour), findings: []corpusFinding{}})
		boss.record(t, project.ID, corpusRun{commit: "p333333", branch: "s10branch", startedAt: corpusMoment(72 * time.Hour), findings: []corpusFinding{}})

		runs := boss.search(t, "q=s10branch")

		assert.Equal(t, []string{"n111111", "o222222", "p333333"}, searchTitles(runs))
		for _, run := range runs {
			assert.Equal(t, "casefile", run.Type)
		}
	})

	t.Run("search-10 findings", func(t *testing.T) {
		older := boss.createProject(t, "s10f-older", true)
		newer := boss.createProject(t, "s10f-newer", true)
		boss.record(t, older.ID, corpusRun{commit: "s10f-1", findings: []corpusFinding{newCorpusFinding("s10f-old").forRule("s10frule").at("s10f/older.go", 1)}})
		boss.record(t, newer.ID, corpusRun{commit: "s10f-2", findings: []corpusFinding{newCorpusFinding("s10f-new").forRule("s10frule").at("s10f/newer.go", 1)}})

		found := boss.search(t, "q=s10frule")

		require.Len(t, found, 2)
		assert.Equal(t, []string{"s10f/newer.go:1", "s10f/older.go:1"}, []string{found[0].Subtitle, found[1].Subtitle})
		assert.Equal(t, []string{"s10f-newer", "s10f-older"}, []string{found[0].ProjectKey, found[1].ProjectKey})
	})

	t.Run("search-11", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			boss.createProject(t, fmt.Sprintf("s11bulk-%02d", i), true)
		}
		holder := boss.createProject(t, "s11-holder", true)
		boss.record(t, holder.ID, corpusRun{commit: "s11-1", findings: []corpusFinding{newCorpusFinding("s11-a").forRule("s11bulk-rule").at("s11bulk/file.go", 1)}})
		require.Len(t, boss.listFindings(t, "project_id="+holder.ID), 1)

		found := boss.search(t, "q=s11bulk")

		require.Len(t, found, 10)
		kinds := map[string]int{}
		for _, result := range found {
			kinds[result.Type]++
		}
		assert.Equal(t, map[string]int{"project": 9, "finding": 1}, kinds)
	})

	t.Run("search-12", func(t *testing.T) {
		project := boss.createProject(t, "s12-payments", true)
		boss.record(t, project.ID, corpusRun{commit: "s12-1", findings: []corpusFinding{newCorpusFinding("s12-a").forRule("S12-Payments-Rule")}})
		lower := boss.search(t, "q=s12-payments")
		require.NotEmpty(t, lower)

		assert.Equal(t, lower, boss.search(t, "q=S12-PAYMENTS"))
		assert.Equal(t, lower, boss.search(t, "q=S12-Payments"))
		ruleLower := boss.search(t, "q=s12-payments-rule")
		require.Len(t, ruleLower, 1)
		assert.Equal(t, ruleLower, boss.search(t, "q=S12-PAYMENTS-RULE"))
		assert.Equal(t, "finding", ruleLower[0].Type)
	})

	t.Run("search-13", func(t *testing.T) {
		project := boss.createProject(t, "s13", true)
		boss.record(t, project.ID, corpusRun{commit: "s13-1", findings: []corpusFinding{newCorpusFinding("s13-a").forRule("s13rule").at("s13/file.go", 1)}})
		require.Len(t, boss.search(t, "q=s13rule"), 1)
		require.Len(t, boss.search(t, "q=s13/file.go"), 1)

		boss.record(t, project.ID, corpusRun{commit: "s13-2", findings: []corpusFinding{}})

		assert.Empty(t, boss.search(t, "q=s13rule"))
		assert.Empty(t, boss.search(t, "q=s13/file.go"))
	})

	t.Run("search-14", func(t *testing.T) {
		project := boss.createProject(t, "s14", true)
		for i := 1; i <= 5; i++ {
			boss.record(t, project.ID, corpusRun{commit: fmt.Sprintf("s14-%d", i), findings: []corpusFinding{newCorpusFinding("s14-a").forRule("s14rule")}})
		}

		found := boss.search(t, "q=s14rule")

		require.Len(t, found, 1)
		assert.Equal(t, "finding", found[0].Type)
	})

	t.Run("search-16 and search-17", func(t *testing.T) {
		for i := 0; i < 300; i++ {
			boss.createProject(t, fmt.Sprintf("s16bulk-%03d", i), false)
		}

		assert.Len(t, boss.search(t, "q=s16bulk"), 10)
		assert.Len(t, boss.search(t, "q=s16bulk&limit=25"), 25)
		assert.Len(t, boss.search(t, "q=s16bulk&limit=200"), 200)
		assert.Len(t, boss.search(t, "q=s16bulk&limit=201"), 200)
		assert.Len(t, boss.search(t, "q=s16bulk&limit=1000"), 200)
	})

	t.Run("search-18", func(t *testing.T) {
		boss.createProject(t, "s18", true)
		require.Len(t, boss.search(t, "q=s18&limit=5"), 1)

		for _, limit := range []string{"ten", "1.5"} {
			status, body := boss.send(t, http.MethodGet, "/search?q=s18&limit="+limit, "")
			assert.Equal(t, http.StatusBadRequest, status, "limit=%q", limit)
			assert.Contains(t, string(body), "limit must be a whole number", "limit=%q", limit)
		}
	})

	t.Run("search-19", func(t *testing.T) {
		boss.createProject(t, "s19", true)
		require.Len(t, boss.search(t, "q=s19"), 1)

		for _, text := range []string{"%00", "s19%00", "%ff%fe"} {
			status, body := boss.send(t, http.MethodGet, "/search?q="+text, "")
			assert.Equal(t, http.StatusBadRequest, status, "q=%s: %s", text, body)
			assert.Contains(t, string(body), "UTF-8", "q=%s", text)
		}
		assert.Equal(t, http.StatusOK, boss.status(t, "/search?q="+url.QueryEscape("año")))
	})

	t.Run("search-20", func(t *testing.T) {
		project := boss.createProject(t, "s20", true)
		boss.record(t, project.ID, corpusRun{commit: "s20-1", findings: []corpusFinding{newCorpusFinding("s20-a").forRule("s20rule").at("app/go.mod", 0)}})

		found := boss.search(t, "q=s20rule")

		require.Len(t, found, 1)
		assert.Equal(t, "app/go.mod", found[0].Subtitle)
		listed := boss.listFindings(t, "project_id="+project.ID)
		require.Len(t, listed, 1)
		assert.Equal(t, 0, listed[0].Line)
	})
}
