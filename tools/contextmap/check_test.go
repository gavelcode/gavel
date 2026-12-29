package contextmap_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/usegavel/gavel/tools/contextmap"
)

func TestCheckMap_PassesWhenTheDrawingIsWhatDrawWrites(t *testing.T) {
	root := writeRepository(t, map[string]string{
		contextmap.MapPath:     drawnMap,
		contextmap.DrawingPath: drawn,
	})

	assert.Empty(t, contextmap.CheckMap(root))
}

func TestCheckMap_FailsWhenTheDrawingIsOutOfDate(t *testing.T) {
	root := writeRepository(t, map[string]string{
		contextmap.MapPath:     drawnMap,
		contextmap.DrawingPath: strings.Replace(drawn, "Judges runs.", "Judges.", 1),
	})

	got := strings.Join(contextmap.CheckMap(root), "\n")

	assert.Contains(t, got, "docs/context-map.md is not what the map says: run `make context-map-gen`")
}

func TestCheckMap_FailsWhenTheDrawingIsMissing(t *testing.T) {
	root := writeRepository(t, map[string]string{contextmap.MapPath: drawnMap})

	got := strings.Join(contextmap.CheckMap(root), "\n")

	assert.Contains(t, got, "docs/context-map.md does not exist: run `make context-map-gen`")
}

func TestCheckMap_FailsWhenTheMapIsMissing(t *testing.T) {
	got := strings.Join(contextmap.CheckMap(t.TempDir()), "\n")

	assert.Contains(t, got, ".gavel/context-map.yml cannot be read")
}

func TestCheckMap_SaysTheProblemsOfTheMapAndOfTheDrawingTogether(t *testing.T) {
	root := writeRepository(t, map[string]string{
		contextmap.MapPath:     strings.Replace(drawnMap, "kind: core", "kind: shiny", 1),
		contextmap.DrawingPath: drawn,
	})

	got := contextmap.CheckMap(root)

	assert.Len(t, got, 2)
}

func TestCheckMap_DoesNotCompareTheDrawingOfAMapItCannotRead(t *testing.T) {
	root := writeRepository(t, map[string]string{
		contextmap.MapPath:     "contexts: [",
		contextmap.DrawingPath: drawn,
	})

	assert.Len(t, contextmap.CheckMap(root), 1)
}
