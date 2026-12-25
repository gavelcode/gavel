package getbaseline

type Result struct {
	Fingerprints          []string
	FingerprintsBySubtype map[string][]string
	ArchIDs               []string
	ArchKnown             bool
	HasPrevious           bool
}
