package getbaseline

type Result struct {
	Fingerprints []string
	ArchIDs      []string
	ArchKnown    bool
	HasPrevious  bool
}
