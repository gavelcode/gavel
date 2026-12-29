package judgeworkspace_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

func workspaceWithFile(t *testing.T) (workspace string) {
	t.Helper()
	workspace = t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, "pkg"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, "pkg", "a.go"), []byte("package pkg\n"), 0o644))
	return workspace
}

func onDisk() judgeworkspace.TargetFiles {
	return judgeworkspace.TargetFiles{Files: osFiles{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestTargetFileInWorkspace_EveryWayOfWritingTheSamePathIsTheSamePath(t *testing.T) {
	workspace := workspaceWithFile(t)

	for name, written := range map[string]string{
		"relative":           "pkg/a.go",
		"dot slash":          "./pkg/a.go",
		"redundant":          "pkg/../pkg//a.go",
		"absolute":           filepath.Join(workspace, "pkg", "a.go"),
		"absolute redundant": filepath.Join(workspace, "pkg", "..", "pkg", "a.go"),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := onDisk().InWorkspace(workspace, written)

			require.NoError(t, err)
			assert.Equal(t, "pkg/a.go", got)
		})
	}
}

func TestTargetFileInWorkspace_AnAbsolutePathThroughASymlinkOfTheWorkspaceIsInsideIt(t *testing.T) {
	workspace := workspaceWithFile(t)
	link := filepath.Join(t.TempDir(), "link")
	require.NoError(t, os.Symlink(workspace, link))

	got, err := onDisk().InWorkspace(workspace, filepath.Join(link, "pkg", "a.go"))

	require.NoError(t, err)
	assert.Equal(t, "pkg/a.go", got)
}

func TestTargetFileInWorkspace_AFileOutsideTheWorkspaceIsRefused(t *testing.T) {
	workspace := workspaceWithFile(t)
	outside := filepath.Join(t.TempDir(), "b.go")
	require.NoError(t, os.WriteFile(outside, []byte("package b\n"), 0o644))

	for name, written := range map[string]string{"absolute": outside, "relative": "../b.go", "climbing and coming back": "pkg/../../b.go"} {
		t.Run(name, func(t *testing.T) {
			_, err := onDisk().InWorkspace(workspace, written)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "outside the workspace")
		})
	}
}

func TestTargetFileInWorkspace_AFileThatDoesNotExistIsRefused(t *testing.T) {
	workspace := workspaceWithFile(t)

	_, err := onDisk().InWorkspace(workspace, "pkg/missing.go")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")
	assert.Contains(t, err.Error(), "pkg/missing.go")
}

func TestTargetFileInWorkspace_ADirectoryIsNotAFile(t *testing.T) {
	workspace := workspaceWithFile(t)

	_, err := onDisk().InWorkspace(workspace, "pkg")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "directory")
}

func TestTargetFileInWorkspace_AnEmptyPathIsRefused(t *testing.T) {
	_, err := onDisk().InWorkspace(workspaceWithFile(t), "  ")

	require.Error(t, err)
	assert.EqualError(t, err, "target file must not be empty")
}

type ownerResolver struct {
	owner    string
	err      error
	asked    []string
	unlisted bool
	listErr  error
}

func (r *ownerResolver) ListsAsSource(_ context.Context, _, _, _ string) (bool, error) {
	return !r.unlisted, r.listErr
}

func (r *ownerResolver) FindOwnerTarget(_ context.Context, _, file string) (string, error) {
	r.asked = append(r.asked, file)
	return r.owner, r.err
}

type buildsNothingError struct{}

func (buildsNothingError) Error() string       { return "bazel query owner: not declared in package" }
func (buildsNothingError) BuildsNothing() bool { return true }

func TestNarrowToTheTargetOfAFile(t *testing.T) {
	project := declaredworkspace.Project{Name: "core", TargetPattern: "//core/...", ExcludePatterns: []string{"//core/gen/..."}}
	cases := map[string]struct {
		resolver *ownerResolver
		project  declaredworkspace.Project
		want     []string
		wantErr  error
		wantText string
	}{
		"the owner is inside the project":      {resolver: &ownerResolver{owner: "//core/lib:lib"}, project: project, want: []string{"//core/lib:lib"}},
		"the owner is excluded by the project": {resolver: &ownerResolver{owner: "//core/gen/api:api"}, project: project, wantErr: judgeworkspace.ErrTargetFileExcluded},
		"the owner is another project's":       {resolver: &ownerResolver{owner: "//web/ui:ui"}, project: project, wantErr: judgeworkspace.ErrProjectOutOfScope},
		"no target builds the file":            {resolver: &ownerResolver{err: buildsNothingError{}}, project: project, wantText: "no Bazel target builds pkg/a.go: Gavel does not analyse it, and neither does CI. If it is code, add it to a target of its BUILD file and try again"},
		"the resolver fails":                   {resolver: &ownerResolver{err: errors.New("bazel down")}, project: project, wantText: "find owner target: bazel down"},
		"the pattern of the project is wrong":  {resolver: &ownerResolver{owner: "//core/lib:lib"}, project: declaredworkspace.Project{Name: "core", TargetPattern: "not a pattern"}, wantText: "read the pattern of project core"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			files := judgeworkspace.TargetFiles{Files: osFiles{}, Resolver: each.resolver, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

			got, err := files.Narrow(context.Background(), "/ws", each.project, "pkg/a.go")

			switch {
			case each.wantErr != nil:
				require.ErrorIs(t, err, each.wantErr)
			case each.wantText != "":
				require.Error(t, err)
				assert.Contains(t, err.Error(), each.wantText)
			default:
				require.NoError(t, err)
				assert.Equal(t, each.want, got)
			}
			assert.Equal(t, []string{"pkg/a.go"}, each.resolver.asked)
		})
	}
}

func TestNoTargetBuildsFileIsATypedError(t *testing.T) {
	files := judgeworkspace.TargetFiles{Files: osFiles{}, Resolver: &ownerResolver{err: buildsNothingError{}}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	_, err := files.Narrow(context.Background(), "/ws", declaredworkspace.Project{Name: "core", TargetPattern: "//core/..."}, "main.go")

	var unbuilt judgeworkspace.NoTargetBuildsFileError
	require.ErrorAs(t, err, &unbuilt)
	assert.Equal(t, "main.go", unbuilt.File)
}

func TestNarrow_AFileThatNoTargetTakesInSrcsIsNotRead(t *testing.T) {
	project := declaredworkspace.Project{Name: "web", TargetPattern: "//web/...", ToolSelection: map[string][]string{"typescript": {"eslint"}}}
	files := judgeworkspace.TargetFiles{Files: osFiles{}, Resolver: &ownerResolver{owner: "//web/app:all", unlisted: true}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	_, err := files.Narrow(context.Background(), "/ws", project, "web/app/vitest.config.ts")

	var nobody judgeworkspace.NobodyAnalysesFileError
	require.ErrorAs(t, err, &nobody)
	assert.Equal(t, "web/app/vitest.config.ts", nobody.File)
	assert.Equal(t, []string{"web"}, nobody.Projects)
}

func TestNarrow_AFileOfALanguageNoEnabledToolReadsIsNotRead(t *testing.T) {
	cases := map[string]struct {
		selection map[string][]string
		file      string
		read      bool
	}{
		"a go file with a go tool":               {map[string][]string{"go": {"golangci-lint"}}, "core/a.go", true},
		"a go file when only rust is enabled":    {map[string][]string{"rust": {"clippy"}}, "core/a.go", false},
		"a sql file whatever is enabled":         {map[string][]string{"go": {"golangci-lint"}}, "core/schema.sql", false},
		"a tsx file with typescript":             {map[string][]string{"typescript": {"eslint"}}, "core/a.tsx", true},
		"a js file with typescript":              {map[string][]string{"typescript": {"eslint"}}, "core/a.js", true},
		"an mts file with typescript":            {map[string][]string{"typescript": {"eslint"}}, "core/a.mts", true},
		"any file when a common tool is enabled": {map[string][]string{"common": {"nocomments"}}, "core/schema.sql", true},
		"a project with no tooling declared":     {nil, "core/a.go", true},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			project := declaredworkspace.Project{Name: "core", TargetPattern: "//core/...", ToolSelection: each.selection}
			files := judgeworkspace.TargetFiles{Files: osFiles{}, Resolver: &ownerResolver{owner: "//core:all"}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

			got, err := files.Narrow(context.Background(), "/ws", project, each.file)

			if each.read {
				require.NoError(t, err)
				assert.Equal(t, []string{"//core:all"}, got)
				return
			}
			var nobody judgeworkspace.NobodyAnalysesFileError
			require.ErrorAs(t, err, &nobody)
		})
	}
}

func TestNarrow_WhenBazelCannotSayWhetherTheFileIsListedTheRunStops(t *testing.T) {
	project := declaredworkspace.Project{Name: "core", TargetPattern: "//core/..."}
	files := judgeworkspace.TargetFiles{Files: osFiles{}, Resolver: &ownerResolver{owner: "//core:all", listErr: errors.New("bazel down")}, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	_, err := files.Narrow(context.Background(), "/ws", project, "core/a.go")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "bazel down")
}
