package getsource

type Coverage struct {
	Covered   []int
	Uncovered []int
}

type Result struct {
	Content  string
	Coverage *Coverage
}
