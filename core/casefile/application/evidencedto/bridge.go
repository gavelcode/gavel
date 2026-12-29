package evidencedto

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"

const BridgeLabel = "bridge — not guaranteed by gavel"

func IsBridge(provenance string) bool {
	return provenance == evidence.ProvenanceBridge.String()
}
