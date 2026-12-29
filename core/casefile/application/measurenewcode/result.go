package measurenewcode

import "github.com/usegavel/gavel/core/casefile/application/evidencedto"

type Result struct {
	Evidence evidencedto.Evidence
	Percent  float64
	Measured bool
}
