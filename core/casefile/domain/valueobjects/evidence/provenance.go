package evidence

import "fmt"

type Provenance struct {
	bridge bool
}

var (
	ProvenanceCatalog = Provenance{}
	ProvenanceBridge  = Provenance{bridge: true}
)

func NewProvenance(value string) (Provenance, error) {
	switch value {
	case "", "catalog":
		return ProvenanceCatalog, nil
	case "bridge":
		return ProvenanceBridge, nil
	default:
		return Provenance{}, fmt.Errorf("%w: %q", ErrInvalidProvenance, value)
	}
}

func (p Provenance) String() string {
	if p.bridge {
		return "bridge"
	}
	return "catalog"
}

func (p Provenance) IsBridge() bool { return p.bridge }

func (p Provenance) GuaranteedByGavel() bool { return !p.bridge }
