package gavelserver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
)

func TestBatchSources_NeverAnEmptyBatchWhateverTheSizeOfTheFirstFile(t *testing.T) {
	bare, err := json.Marshal(sendtoserver.SourceFile{Path: "a.go"})
	require.NoError(t, err)
	exactlyTheLimit := sendtoserver.SourceFile{Path: "a.go", Content: strings.Repeat("x", gavelserver.MaxBatchBytes-gavelserver.BatchOverhead-len(bare))}

	batches, leftOut := gavelserver.BatchSources([]sendtoserver.SourceFile{exactlyTheLimit, {Path: "b.go", Content: "x"}})

	for _, batch := range batches {
		assert.NotEmpty(t, batch)
	}
	sent := 0
	for _, batch := range batches {
		sent += len(batch)
	}
	assert.Equal(t, 2, sent+len(leftOut), "every file is sent or left out")
}
