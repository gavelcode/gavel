package finalize

import (
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
)

func extractFindings(evidences []evidence.Evidence) []finding.Finding {
	var all []finding.Finding
	for _, ev := range evidences {
		fc, ok := ev.Content().(finding.Content)
		if !ok {
			continue
		}
		all = append(all, fc.Findings()...)
	}
	return all
}

func extractFingerprintStrings(findings []finding.Finding) []string {
	if len(findings) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(findings))
	fps := make([]string, 0, len(findings))
	for _, f := range findings {
		v := f.ID().Value()
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		fps = append(fps, v)
	}
	return fps
}

func extractArchIDStrings(evidences []evidence.Evidence) ([]string, bool) {
	var ids []string
	seen := make(map[string]struct{})
	evaluated := false
	for _, ev := range evidences {
		ac, ok := ev.Content().(architecture.Content)
		if !ok {
			continue
		}
		evaluated = true
		for _, v := range ac.Violations() {
			if _, dup := seen[v.ID()]; dup {
				continue
			}
			seen[v.ID()] = struct{}{}
			ids = append(ids, v.ID())
		}
	}
	return ids, evaluated
}
