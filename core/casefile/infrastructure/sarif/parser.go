package sarif

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

const (
	unknownFilePath = "unknown"

	levelError   = "error"
	levelWarning = "warning"
	levelNote    = "note"
	levelNone    = "none"
)

type SourceReader interface {
	ReadLine(filePath string, line int) (string, error)
}

type ParserOption func(*Parser)

func WithSourceReader(r SourceReader) ParserOption {
	return func(p *Parser) {
		p.source = r
	}
}

type Parser struct {
	source SourceReader
}

var _ parsefindings.Parser = (*Parser)(nil)

func NewParser(opts ...ParserOption) *Parser {
	p := &Parser{}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func (p *Parser) Parse(_ context.Context, data []byte) ([]parsefindings.Parsed, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDecodeSARIF, err)
	}

	var out []parsefindings.Parsed
	for _, run := range doc.Runs {
		toolName := run.Tool.Driver.Name
		ruleLevels := indexRuleLevels(run.Tool.Driver.Rules)
		for position, result := range run.Results {
			parsed, err := toParsed(toolName, ruleLevels, result)
			if err != nil {
				return nil, fmt.Errorf("%w: result %d: %w", ErrInvalidResult, position, err)
			}
			if parsed.ToolFingerprint == "" {
				parsed.LineText, err = lineTextOf(p.source, parsed.FilePath, parsed.Line)
				if err != nil {
					return nil, fmt.Errorf("read the source line of result %d (%s:%d): %w", position, parsed.FilePath, parsed.Line, err)
				}
			}
			out = append(out, parsed)
		}
	}
	return out, nil
}

func indexRuleLevels(rules []ruleDescriptor) map[string]string {
	idx := make(map[string]string, len(rules))
	for _, r := range rules {
		if r.ID == "" {
			continue
		}
		idx[r.ID] = r.DefaultConfiguration.Level
	}
	return idx
}

func toParsed(toolName string, ruleLevels map[string]string, result result) (parsefindings.Parsed, error) {
	if strings.TrimSpace(result.RuleID) == "" {
		return parsefindings.Parsed{}, fmt.Errorf("%w: missing ruleId", ErrInvalidResult)
	}

	level := result.Level
	if level == "" {
		level = ruleLevels[result.RuleID]
	}
	severity := mapLevel(level)

	filePath, line := extractLocation(result)
	toolFingerprint := toolFingerprintOf(result)

	return parsefindings.Parsed{
		Driver:          toolName,
		RuleID:          result.RuleID,
		Severity:        severity,
		FilePath:        filePath,
		Line:            line,
		Message:         result.Message.Text,
		ToolFingerprint: toolFingerprint,
	}, nil
}

func mapLevel(level string) finding.Severity {
	switch level {
	case levelError:
		return finding.SeverityError
	case levelNote, levelNone:
		return finding.SeverityNote
	case levelWarning, "":
		return finding.SeverityWarning
	default:
		return finding.SeverityWarning
	}
}

func extractLocation(r result) (string, int) {
	if len(r.Locations) == 0 {
		return unknownFilePath, 0
	}
	loc := r.Locations[0]
	filePath := loc.PhysicalLocation.ArtifactLocation.URI
	if filePath == "" {
		filePath = unknownFilePath
	}
	filePath = normalizePath(filePath)
	return filePath, loc.PhysicalLocation.Region.StartLine
}

const (
	fileURIPrefix  = "file://"
	execrootMarker = "execroot/_main/"
	bazelOutPrefix = "bazel-out/"
	bazelBinDir    = "/bin/"
)

func normalizePath(path string) string {
	path = unescapeURI(path)
	path = strings.TrimPrefix(path, fileURIPrefix)
	if idx := strings.Index(path, execrootMarker); idx != -1 {
		path = path[idx+len(execrootMarker):]
	}
	return trimBazelBinPrefix(path)
}

func unescapeURI(uri string) string {
	if !strings.Contains(uri, "%") {
		return uri
	}
	var decoded strings.Builder
	for index := 0; index < len(uri); index++ {
		if uri[index] == '%' && index+2 < len(uri) && hexValue(uri[index+1]) >= 0 && hexValue(uri[index+2]) >= 0 {
			decoded.WriteByte(byte(hexValue(uri[index+1])<<4 | hexValue(uri[index+2])))
			index += 2
			continue
		}
		decoded.WriteByte(uri[index])
	}
	return decoded.String()
}

const hexLetterOffset = 10

func hexValue(character byte) int {
	switch {
	case character >= '0' && character <= '9':
		return int(character - '0')
	case character >= 'a' && character <= 'f':
		return int(character-'a') + hexLetterOffset
	case character >= 'A' && character <= 'F':
		return int(character-'A') + hexLetterOffset
	}
	return -1
}

func trimBazelBinPrefix(path string) string {
	rest, ok := strings.CutPrefix(path, bazelOutPrefix)
	if !ok {
		return path
	}
	config, tail, ok := strings.Cut(rest, bazelBinDir)
	if !ok || config == "" || strings.Contains(config, "/") || tail == "" {
		return path
	}
	return tail
}

func toolFingerprintOf(run result) string {
	if v := firstNonEmptyByKey(run.Fingerprints); v != "" {
		return v
	}
	return firstNonEmptyByKey(run.PartialFingerprints)
}

func lineTextOf(src SourceReader, filePath string, line int) (string, error) {
	if src == nil {
		return "", nil
	}
	content, err := src.ReadLine(filePath, line)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrNoSuchLine) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the line %d of %s: %w", line, filePath, err)
	}
	return content, nil
}

func firstNonEmptyByKey(message map[string]string) string {
	if len(message) == 0 {
		return ""
	}
	keys := make([]string, 0, len(message))
	for k := range message {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := message[k]; v != "" {
			return v
		}
	}
	return ""
}
