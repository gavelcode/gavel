package gavelserver

import "github.com/usegavel/gavel/core/casefile/application/evidencedto"

const MaxEvidenceBytes = maxEvidenceBytes

func EstimatedBytes(held evidencedto.Evidence) int { return estimatedBytes(held) }
