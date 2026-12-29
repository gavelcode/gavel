package lcov

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	"github.com/usegavel/gavel/core/platform/infrastructure/bazel/buildoutput"
)

type Parser struct{}

var _ parsecoverage.Parser = (*Parser)(nil)

func NewParser() *Parser {
	return &Parser{}
}

type fileRecords struct {
	lines         map[int]int
	total         int
	covered       int
	summaryRecord int
	direct        bool
}

func (p *Parser) Parse(_ context.Context, data []byte) (parsecoverage.Parsed, error) {
	if len(data) == 0 {
		return parsecoverage.Parsed{}, nil
	}

	files := make(map[string]*fileRecords)
	orphan := &fileRecords{}
	var current *fileRecords
	var currentPath string
	record := 0
	hasOrphan := false

	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "SF:"):
			record++
			name, fromOutput := buildoutput.WorkspaceName(strings.TrimPrefix(line, "SF:"))
			currentPath = name
			current = files[currentPath]
			if current == nil {
				current = &fileRecords{}
				files[currentPath] = current
			}
			if !fromOutput {
				current.direct = true
			}
		case strings.HasPrefix(line, "DA:"):
			if current == nil {
				continue
			}
			lineNum, hitCount, err := parseDARecord(line)
			if err != nil {
				return parsecoverage.Parsed{}, err
			}
			if current.lines == nil {
				current.lines = make(map[int]int)
			}
			if existing, exists := current.lines[lineNum]; !exists || hitCount > existing {
				current.lines[lineNum] = hitCount
			}
		case strings.HasPrefix(line, "LF:"):
			count, err := parseCount(line, "LF:")
			if err != nil {
				return parsecoverage.Parsed{}, fmt.Errorf("line count: %w", err)
			}
			if current == nil {
				orphan.total += count
				hasOrphan = true
				continue
			}
			if current.summaryRecord == 0 || current.summaryRecord == record {
				current.total, current.summaryRecord = count, record
			}
		case strings.HasPrefix(line, "LH:"):
			count, err := parseCount(line, "LH:")
			if err != nil {
				return parsecoverage.Parsed{}, fmt.Errorf("hit count: %w", err)
			}
			if current == nil {
				orphan.covered += count
				hasOrphan = true
				continue
			}
			if current.summaryRecord == 0 || current.summaryRecord == record {
				current.covered, current.summaryRecord = count, record
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return parsecoverage.Parsed{}, fmt.Errorf("%w: %w", ErrScanLCOV, err)
	}

	parsed := parsecoverage.Parsed{}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	if hasOrphan {
		parsed.Files = append(parsed.Files, parsecoverage.File{TotalLines: orphan.total, CoveredLines: orphan.covered})
	}
	for _, path := range paths {
		records := files[path]
		parsed.Files = append(parsed.Files, parsecoverage.File{
			Path:         path,
			Lines:        records.lines,
			TotalLines:   records.total,
			CoveredLines: records.covered,

			FromBuildOutput: !records.direct,
		})
	}
	return parsed, nil
}

const (
	daSplitLimit = 3
	daMinParts   = 2
)

func parseDARecord(line string) (int, int, error) {
	parts := strings.SplitN(strings.TrimPrefix(line, "DA:"), ",", daSplitLimit)
	if len(parts) < daMinParts {
		return 0, 0, fmt.Errorf("%w: DA: expected line,count", ErrInvalidLine)
	}
	lineNum, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("%w: DA line number: %w", ErrInvalidLine, err)
	}
	hitCount, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("%w: DA hit count: %w", ErrInvalidLine, err)
	}
	return lineNum, hitCount, nil
}
