package gavelserver

import (
	"fmt"
	"math"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

func fits(what string, value int) error {
	if value < math.MinInt32 || value > math.MaxInt32 {
		return fmt.Errorf("%s %d does not fit in 32 bits, which is what the server accepts", what, value)
	}
	return nil
}

func evidenceFits(held evidencedto.Evidence) error {
	for _, finding := range held.Findings {
		if err := fits("line of "+finding.FilePath, finding.Line); err != nil {
			return err
		}
	}
	if held.Coverage != nil {
		if err := coverageFits(held.Coverage); err != nil {
			return err
		}
	}
	if held.NewCodeCoverage != nil {
		if err := fits("covered lines of new code", held.NewCodeCoverage.CoveredLines); err != nil {
			return err
		}
		if err := fits("coverable lines of new code", held.NewCodeCoverage.CoverableLines); err != nil {
			return err
		}
	}
	return nil
}

func coverageFits(held *evidencedto.Coverage) error {
	if err := fits("total lines of coverage", held.TotalLines); err != nil {
		return err
	}
	if err := fits("covered lines of coverage", held.CoveredLines); err != nil {
		return err
	}
	for _, language := range held.ByLanguage {
		if err := fits("total lines of "+language.Language, language.TotalLines); err != nil {
			return err
		}
		if err := fits("covered lines of "+language.Language, language.CoveredLines); err != nil {
			return err
		}
	}
	for _, file := range held.ByFile {
		for _, lines := range [][]int{file.Covered, file.Uncovered} {
			for _, line := range lines {
				if err := fits("line of "+file.FilePath, line); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func ruleFits(rule sendtoserver.GateRule) error {
	if rule.MinResolved != nil {
		if err := fits("min_resolved of "+rule.Subtype, *rule.MinResolved); err != nil {
			return err
		}
	}
	for _, name := range []string{"maxError", "maxWarning", "maxNote", "max"} {
		threshold, given := rule.Thresholds[name]
		if !given {
			continue
		}
		if threshold != math.Trunc(threshold) || threshold < math.MinInt32 || threshold > math.MaxInt32 {
			return fmt.Errorf("%s of %s is %v: it must be a whole number that fits in 32 bits", name, rule.Subtype, threshold)
		}
	}
	return nil
}
