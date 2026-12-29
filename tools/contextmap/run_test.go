package contextmap_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/tools/contextmap"
)

func run(args ...string) (int, string, string) {
	result := contextmap.Run(args)
	return result.Code, result.Out, result.Err
}

func TestRun_DrawWritesTheDrawing(t *testing.T) {
	root := writeRepository(t, map[string]string{contextmap.MapPath: drawnMap})

	code, _, errs := run("draw", root)

	require.Zero(t, code, errs)
	written, err := os.ReadFile(filepath.Join(root, contextmap.DrawingPath))
	require.NoError(t, err)
	assert.Equal(t, drawn, string(written))
}

func TestRun_DrawRefusesAMapWithProblems(t *testing.T) {
	root := writeRepository(t, map[string]string{contextmap.MapPath: "contexts: ["})

	code, _, errs := run("draw", root)

	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "is not valid YAML")
	assert.NoFileExists(t, filepath.Join(root, contextmap.DrawingPath))
}

func TestRun_DrawFailsWhenTheDrawingCannotBeWritten(t *testing.T) {
	root := writeRepository(t, map[string]string{contextmap.MapPath: drawnMap, "docs": "a file"})

	code, _, errs := run("draw", root)

	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "cannot write docs/context-map.md")
}

func TestRun_CheckPassesAndFailsWithEveryProblem(t *testing.T) {
	good := writeRepository(t, map[string]string{contextmap.MapPath: drawnMap, contextmap.DrawingPath: drawn})
	code, out, _ := run("check", good)
	assert.Zero(t, code)
	assert.Contains(t, out, "context map is consistent")

	bad := writeRepository(t, map[string]string{contextmap.MapPath: drawnMap})
	code, _, errs := run("check", bad)
	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "does not exist")
}

func TestRun_CodeFailsWithTheListAndTheCount(t *testing.T) {
	root := writeRepository(t, map[string]string{
		"go.mod":           "module " + module + "\n",
		contextmap.MapPath: codeMap,
	})

	code, _, errs := run("code", root)

	assert.Equal(t, 1, code)
	assert.Contains(t, errs, "has no folder core/project")
	assert.Regexp(t, `\d+ problems`, errs)
}

func TestRun_CodePassesOnACleanRepository(t *testing.T) {
	code, out, _ := run("code", writeRepository(t, cleanRepository()))

	assert.Zero(t, code)
	assert.Contains(t, out, "code obeys the context map")
}

func TestRun_Usage(t *testing.T) {
	for _, args := range [][]string{{}, {"draw"}, {"nope", "."}, {"draw", ".", "x"}} {
		code, _, errs := run(args...)
		assert.Equal(t, 2, code)
		assert.Contains(t, errs, "usage: contextmap draw|check|code <repository>")
	}
}
