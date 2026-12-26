package v1integration

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/bazelbuild/rules_go/go/runfiles"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	searchquery "github.com/usegavel/gavel/core/supporting/application/search"
)

func TestSearch_EmptyQuery(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/search", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Results []any `json:"results"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Empty(t, body.Results)
}

func TestSearch_WithResults(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)

	fixture.searches.add(fixture.defTenantID, searchquery.SearchResult{
		Type: "project", ID: "p-1", Title: "Core", Subtitle: "go", URL: "/projects/core",
	})

	res := fixture.do(t, http.MethodGet, "/search?q=core", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Results []struct {
			Title string `json:"title"`
		} `json:"results"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Results, 1)
	require.Equal(t, "Core", body.Results[0].Title)
}

func TestSearch_NeverAnswersWithWhatBelongsToAnotherTenant(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	fixture.searches.add(uuid.NewString(), searchquery.SearchResult{
		Type: "project", ID: "p-other", Title: "Core of another tenant", Subtitle: "other", URL: "/projects/other",
	})
	fixture.searches.add(fixture.defTenantID, searchquery.SearchResult{
		Type: "project", ID: "p-mine", Title: "Core of mine", Subtitle: "mine", URL: "/projects/mine",
	})

	res := fixture.do(t, http.MethodGet, "/search?q=core", nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Results []struct {
			ID string `json:"id"`
		} `json:"results"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Results, 1)
	require.Equal(t, "p-mine", body.Results[0].ID)
}

func TestSearch_RequiresAnAuthenticatedPrincipal(t *testing.T) {
	fixture := newTestFixture(t)

	res := fixture.do(t, http.MethodGet, "/search?q=core", nil, nil)

	require.Equal(t, http.StatusUnauthorized, res.Code, res.Body.String())
}

func TestGetProjectSource_RejectsMissingParams(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)

	res := f.do(t, http.MethodGet, "/projects/core/source", nil, cookie)
	require.Equal(t, http.StatusBadRequest, res.Code)
}

func TestGetProjectSource_Success(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	id := seedProject(f, "core", "Core")
	f.blobs.put(id, "abc123", "main.go", []byte("package main\n"))

	res := f.do(t, http.MethodGet, "/projects/core/source?commit=abc123&path=main.go", nil, cookie)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Equal(t, "package main\n", res.Body.String())
}

func TestGetProjectSource_StoredHTMLIsServedAsText(t *testing.T) {
	f := newTestFixture(t)
	cookie := f.loginCookie(t, adminEmail, adminPassword)
	id := seedProject(f, "core", "Core")
	f.blobs.putTyped(id, "abc123", "page.html", []byte("<h1>x</h1>"), "text/html; charset=utf-8")

	res := f.do(t, http.MethodGet, "/projects/core/source?commit=abc123&path=page.html", nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Equal(t, "text/plain; charset=utf-8", res.Header().Get("Content-Type"))
	require.Equal(t, "<h1>x</h1>", res.Body.String())
}

const contractMaxLimit = 200

type contractOperation struct {
	path string
	id   string
}

func operationsDeclaringLimit(t *testing.T) []contractOperation {
	t.Helper()
	rf, err := runfiles.New()
	require.NoError(t, err)
	dir, err := rf.Rlocation("_main/openapi/v1")
	require.NoError(t, err)

	docs := map[string]map[string]any{}
	load := func(name string) map[string]any {
		if doc, ok := docs[name]; ok {
			return doc
		}
		raw := readContract(t, filepath.Join(dir, name))
		var doc map[string]any
		require.NoError(t, yaml.Unmarshal(raw, &doc))
		docs[name] = doc
		return doc
	}

	root := load("openapi.yaml")
	paths, ok := root["paths"].(map[string]any)
	require.True(t, ok)

	var out []contractOperation
	for path, item := range paths {
		resolved := resolvePathItem(t, load, item)
		get, ok := resolved["get"].(map[string]any)
		if !ok {
			continue
		}
		if !declaresLimit(resolved["parameters"]) && !declaresLimit(get["parameters"]) {
			continue
		}
		id, _ := get["operationId"].(string)
		out = append(out, contractOperation{path: path, id: id})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

func resolvePathItem(t *testing.T, load func(string) map[string]any, item any) map[string]any {
	t.Helper()
	node, ok := item.(map[string]any)
	require.True(t, ok)
	ref, isRef := node["$ref"].(string)
	if !isRef {
		return node
	}
	file, pointer, found := strings.Cut(ref, "#")
	require.True(t, found, ref)
	var current any = load(file)
	for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		next, ok := current.(map[string]any)
		require.True(t, ok, ref)
		current = next[part]
	}
	resolved, ok := current.(map[string]any)
	require.True(t, ok, ref)
	return resolved
}

func declaresLimit(parameters any) bool {
	list, ok := parameters.([]any)
	if !ok {
		return false
	}
	for _, entry := range list {
		param, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		ref, _ := param["$ref"].(string)
		if strings.HasSuffix(ref, "/parameters/Limit") || param["name"] == "limit" {
			return true
		}
	}
	return false
}

func exampleRequestPath(path string) string {
	replacer := strings.NewReplacer("{key}", "core", "{name}", "core", "{id}", "00000000-0000-0000-0000-000000000001")
	return replacer.Replace(path)
}

func TestEveryListOfTheContractCapsTheLimitItSendsToItsFinder(t *testing.T) {
	operations := operationsDeclaringLimit(t)
	require.GreaterOrEqual(t, len(operations), 8)

	for _, operation := range operations {
		t.Run(operation.id, func(t *testing.T) {
			fixture := newTestFixture(t)
			cookie := fixture.loginCookie(t, adminEmail, adminPassword)
			projectID := seedProject(fixture, "core", "Core")
			fixture.limits.reset()

			query := url.Values{"limit": {"100000"}, "q": {"core"}, "project_id": {projectID}}
			path := strings.ReplaceAll(exampleRequestPath(operation.path), "00000000-0000-0000-0000-000000000001", fixture.viewer.ID().String())
			res := fixture.do(t, http.MethodGet, path+"?"+query.Encode(), nil, cookie)
			require.Less(t, res.Code, http.StatusInternalServerError, res.Body.String())

			seen := fixture.limits.seen()
			require.NotEmpty(t, seen, "%s never reached a finder: %d %s", operation.id, res.Code, res.Body.String())
			for _, limit := range seen {
				require.LessOrEqual(t, limit, contractMaxLimit, operation.id)
			}
		})
	}
}

func TestAListAnswersTheCappedPageAndAnExtraCursorForTheRest(t *testing.T) {
	fixture := newTestFixture(t)
	cookie := fixture.loginCookie(t, adminEmail, adminPassword)
	for i := 0; i < contractMaxLimit+5; i++ {
		seedProject(fixture, fmt.Sprintf("p%03d", i), "P")
	}

	res := fixture.do(t, http.MethodGet, "/projects?limit=100000", nil, cookie)

	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var body struct {
		Items      []any   `json:"items"`
		NextCursor *string `json:"next_cursor"`
	}
	mustDecode(t, res.Body.Bytes(), &body)
	require.Len(t, body.Items, contractMaxLimit)
	require.NotNil(t, body.NextCursor)
}

func readContract(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	return raw
}
