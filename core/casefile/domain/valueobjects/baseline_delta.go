package valueobjects

type BaselineDelta struct {
	findingsResolved int
	archResolved     int
	previousCoverage *float64
	currentCoverage  float64
}

func NewBaselineDelta(findingsResolved, archResolved int, previousCoverage *float64, currentCoverage float64) BaselineDelta {
	delta := BaselineDelta{
		findingsResolved: findingsResolved,
		archResolved:     archResolved,
		currentCoverage:  currentCoverage,
	}
	if previousCoverage != nil {
		copied := *previousCoverage
		delta.previousCoverage = &copied
	}
	return delta
}

func (delta BaselineDelta) FindingsResolved() int { return delta.findingsResolved }

func (delta BaselineDelta) ArchResolved() int { return delta.archResolved }

func (delta BaselineDelta) CurrentCoverage() float64 { return delta.currentCoverage }

func (delta BaselineDelta) PreviousCoverage() (float64, bool) {
	if delta.previousCoverage == nil {
		return 0, false
	}
	return *delta.previousCoverage, true
}
