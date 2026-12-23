package listfindingsbyfile

import "github.com/usegavel/gavel/core/casefile/application/listfindings"

type Result struct {
	Findings []listfindings.FindingView
}
