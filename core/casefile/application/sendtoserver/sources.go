package sendtoserver

import "encoding/json"

const (
	maxFilesPerBatch = 500
	maxBatchBytes    = 4 << 20
	batchOverhead    = len(`{"files":[]}`)
)

func batchSources(files []SourceFile) ([][]SourceFile, []string) {
	var (
		batches [][]SourceFile
		leftOut []string
		current []SourceFile
		size    = batchOverhead
	)
	for _, file := range files {
		encoded, err := json.Marshal(file)
		if err != nil || batchOverhead+len(encoded) > maxBatchBytes {
			leftOut = append(leftOut, file.Path)
			continue
		}
		if len(current) == maxFilesPerBatch || size+len(encoded)+1 > maxBatchBytes {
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
