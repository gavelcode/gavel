package gavelserver

import (
	"encoding/json"

	"github.com/usegavel/gavel/core/casefile/application/savesource"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

const (
	maxFilesPerBatch = savesource.MaxFiles
	maxBatchBytes    = 4 << 20
	batchOverhead    = len(`{"files":[]}`)
)

func batchSources(files []sendtoserver.SourceFile) ([][]sendtoserver.SourceFile, []string) {
	var (
		batches [][]sendtoserver.SourceFile
		leftOut []string
		current []sendtoserver.SourceFile
		size    = batchOverhead
	)
	for _, file := range files {
		encoded, err := json.Marshal(file)
		if err != nil || batchOverhead+len(encoded) > maxBatchBytes {
			leftOut = append(leftOut, file.Path)
			continue
		}
		if len(current) > 0 && (len(current) == maxFilesPerBatch || size+len(encoded)+1 > maxBatchBytes) {
			batches = append(batches, current)
			current, size = nil, batchOverhead
		}
		current = append(current, file)
		size += len(encoded) + 1
	}
	if len(current) > 0 {
		batches = append(batches, current)
	}
	return batches, leftOut
}
