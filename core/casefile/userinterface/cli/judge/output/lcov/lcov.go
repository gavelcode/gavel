package lcov

import (
	"fmt"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
)

func Of(files []evidencedto.FileCoverage) []byte {
	hits := make(map[string]map[int]bool)
	var order []string
	for _, file := range files {
		lines, known := hits[file.FilePath]
		if !known {
			lines = make(map[int]bool)
			hits[file.FilePath] = lines
			order = append(order, file.FilePath)
		}
		for _, line := range file.Uncovered {
			if _, seen := lines[line]; !seen {
				lines[line] = false
			}
		}
		for _, line := range file.Covered {
			lines[line] = true
		}
	}
	var out strings.Builder
	for _, path := range order {
		lines := hits[path]
		numbers := make([]int, 0, len(lines))
		for line := range lines {
			numbers = append(numbers, line)
		}
		sort.Ints(numbers)
		covered := 0
		fmt.Fprintf(&out, "SF:%s\n", path)
		for _, line := range numbers {
			count := 0
			if lines[line] {
				count = 1
				covered++
			}
			fmt.Fprintf(&out, "DA:%d,%d\n", line, count)
		}
		fmt.Fprintf(&out, "LF:%d\nLH:%d\nend_of_record\n", len(numbers), covered)
	}
	return []byte(out.String())
}
