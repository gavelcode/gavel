package getfilecoverage

type Result struct {
	Found     bool
	Covered   []int
	Uncovered []int
}
