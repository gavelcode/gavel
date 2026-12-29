package gavelserver

import (
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

const MaxEvidenceBytes = maxEvidenceBytes

func EstimatedBytes(held evidencedto.Evidence) int { return estimatedBytes(held) }

func BatchSources(files []sendtoserver.SourceFile) ([][]sendtoserver.SourceFile, []string) {
	return batchSources(files)
}

const (
	MaxBatchBytes = maxBatchBytes
	BatchOverhead = batchOverhead
)

const ProjectsPerRequest = projectsPerRequest
