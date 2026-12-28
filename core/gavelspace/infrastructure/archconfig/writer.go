package archconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
)

const (
	gavelDirectory   = ".gavel"
	architectureFile = "architecture.yml"
	directoryMode    = 0o755
	fileMode         = 0o644
)

var plainScalar = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

var reservedScalars = []string{"y", "n", "yes", "no", "on", "off", "true", "false", "null"}

func Write(workspace string, policy archpolicy.Policy) error {
	directory := filepath.Join(workspace, gavelDirectory)
	if err := os.MkdirAll(directory, directoryMode); err != nil {
		return fmt.Errorf("%w: create %s: %w", ErrWriteConfig, directory, err)
	}
	path := filepath.Join(directory, architectureFile)
	if err := os.WriteFile(path, []byte(render(policy)), fileMode); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrWriteConfig, path, err)
	}
	return nil
}

func render(policy archpolicy.Policy) string {
	var out strings.Builder
	out.WriteString("layers:\n")
	for _, layer := range policy.Layers() {
		quoted := make([]string, 0, len(layer.Patterns()))
		for _, value := range layer.Patterns() {
			quoted = append(quoted, strconv.Quote(value))
		}
		out.WriteString("  " + scalar(layer.Name()) + ": [" + strings.Join(quoted, ", ") + "]\n")
	}
	rules := policy.DenyRules()
	if len(rules) > 0 {
		out.WriteString("\nrules:\n")
		for index, rule := range rules {
			if index > 0 {
				out.WriteString("\n")
			}
			denied := make([]string, 0, len(rule.Deny()))
			for _, name := range rule.Deny() {
				denied = append(denied, scalar(name))
			}
			out.WriteString("  - name: " + scalar(rule.Name()) + "\n")
			out.WriteString("    source: " + scalar(rule.Source()) + "\n")
			out.WriteString("    deny: [" + strings.Join(denied, ", ") + "]\n")
		}
	}
	if policy.DetectCycles() {
		out.WriteString("\ndetect_cycles: true\n")
	}
	return out.String()
}

func scalar(value string) string {
	if plainScalar.MatchString(value) && !slices.Contains(reservedScalars, strings.ToLower(value)) {
		return value
	}
	return strconv.Quote(value)
}
