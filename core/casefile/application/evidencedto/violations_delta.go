package evidencedto

type ViolationsDelta struct {
	NewCount      int
	FixedCount    int
	ExistingCount int
	NewIDs        map[string]bool
}
