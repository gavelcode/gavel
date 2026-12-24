package parsecoverage

type Parsed struct {
	Files []File
}

type File struct {
	Path         string
	Lines        map[int]int
	TotalLines   int
	CoveredLines int
}

func (f File) HasLines() bool {
	return len(f.Lines) > 0 || f.TotalLines > 0
}
