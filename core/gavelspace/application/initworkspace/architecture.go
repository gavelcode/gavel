package initworkspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/analysisplan"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
)

type architecturePlan struct {
	needing []string
	kept    bool
	starter *archpolicy.Starter
	covered []string
	looked  archpolicy.Starter
}

func (p architecturePlan) state() ArchitectureState {
	switch {
	case p.kept:
		return ArchitectureKept
	case p.starter != nil:
		return ArchitectureCreated
	default:
		return ArchitectureAbsent
	}
}

func (p architecturePlan) archtestFor(language string) bool {
	return slices.Contains(p.covered, language)
}

func (h *Handler) languagesWithArchitectureTools(languages []string) []string {
	var needing []string
	for _, language := range languages {
		if len(analysisplan.Tools(h.deps.Catalog.ToolsForLanguage(language)).ReadingArchitectureFile()) > 0 {
			needing = append(needing, language)
		}
	}
	return needing
}

func (h *Handler) architectureFor(workspace string, needing []string) (architecturePlan, error) {
	plan := architecturePlan{needing: needing}
	_, err := h.deps.Architecture.LoadPolicy(workspace)
	switch {
	case err == nil:
		plan.kept = true
		plan.covered = slices.Clone(needing)
		return plan, nil
	case !errors.Is(err, loadgavelspace.ErrNoArchPolicy):
		return architecturePlan{}, fmt.Errorf("%w: %w", ErrUnusableArchitecture, err)
	}

	if len(needing) == 0 {
		return plan, nil
	}
	walk := h.deps.Folders.Walk(workspace)
	starter, found := archpolicy.NewStarter(needing, walk.Folders())
	plan.looked = starter
	if found {
		plan.starter = &starter
		for _, language := range needing {
			if starter.Covers(language) {
				plan.covered = append(plan.covered, language)
			}
		}
	}
	if walkErr := walk.Err(); walkErr != nil && len(plan.covered) < len(needing) {
		return architecturePlan{}, fmt.Errorf("%w: a folder of the repository could not be read, so the layers may exist: %w", ErrMissingArchitecture, walkErr)
	}
	return plan, nil
}

func (h *Handler) writeStarter(workspace string, plan architecturePlan) error {
	if plan.starter == nil {
		return nil
	}
	if err := h.deps.Architecture.Write(workspace, plan.starter.Policy()); err != nil {
		return fmt.Errorf("%w: .gavel/architecture.yml: %w", ErrWriteDeclaration, err)
	}
	return nil
}

func (h *Handler) unchecked(plan architecturePlan, leavingOut bool) ([]UncheckedLanguage, []string) {
	if plan.kept {
		return nil, nil
	}
	var languages []UncheckedLanguage
	var all []string
	for _, language := range plan.needing {
		if plan.archtestFor(language) {
			continue
		}
		var tools []string
		if leavingOut {
			tools = analysisplan.Tools(h.deps.Catalog.ToolsForLanguage(language)).ReadingArchitectureFile()
		}
		absence := plan.looked.AbsenceOf(language)
		languages = append(languages, UncheckedLanguage{Language: language, Found: absence.Found(), Reason: absence.Reason(), Tools: tools})
		for _, tool := range tools {
			if !slices.Contains(all, tool) {
				all = append(all, tool)
			}
		}
	}
	slices.Sort(all)
	return languages, all
}

func missingArchitecture(need declaration.ArchitectureNeed, plan architecturePlan) error {
	looked := make([]string, 0, len(need.Languages()))
	for _, language := range need.Languages() {
		looked = append(looked, fmt.Sprintf("%s: %s", language, plan.looked.AbsenceOf(language).Reason()))
	}
	return fmt.Errorf("%w: %s and there is no .gavel/architecture.yml, nor any folder gavel knows to propose one (%s): write .gavel/architecture.yml, or %s",
		ErrMissingArchitecture, need.Sentence(), strings.Join(looked, "; "), need.TakeOut())
}
