package initgavel

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"

	"github.com/usegavel/gavel/core/gavelspace/application/checkpattern"
	"github.com/usegavel/gavel/core/gavelspace/application/initworkspace"
)

type Questions interface {
	ProjectName(defaultName string) (string, error)
	Projects() ([]initworkspace.ProjectAnswer, error)
}

type Offer interface {
	Languages() []string
	ToolsForLanguage(language string) []string
}

type Prompts struct {
	offer Offer
}

func NewPrompts(offer Offer) *Prompts {
	if offer == nil {
		panic("initgavel: the offer of languages must not be nil")
	}
	return &Prompts{offer: offer}
}

func languageOptions(offer Offer) []huh.Option[string] {
	languages := offer.Languages()
	options := make([]huh.Option[string], 0, len(languages))
	for _, language := range languages {
		options = append(options, huh.NewOption(language+" ("+strings.Join(offer.ToolsForLanguage(language), ", ")+")", language))
	}
	return options
}

func (p *Prompts) ProjectName(defaultName string) (string, error) {
	return promptProjectName(defaultName)
}

func (p *Prompts) Projects() ([]initworkspace.ProjectAnswer, error) { return promptProjects(p.offer) }

func promptProjectName(defaultName string) (string, error) {
	name := defaultName
	err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Project name").
				Description("Identifies this workspace in Gavel reports and the dashboard.").
				Value(&name).
				Placeholder(defaultName).
				Validate(validateNotBlank("project name")),
		),
	).WithShowHelp(true).Run()
	if err != nil {
		return "", err
	}
	if name == "" {
		name = defaultName
	}
	return name, nil
}

func promptProjects(offer Offer) ([]initworkspace.ProjectAnswer, error) {
	var projects []initworkspace.ProjectAnswer

	for i := 0; ; i++ {
		proj, err := promptProject(i, offer)
		if err != nil {
			return nil, err
		}
		projects = append(projects, initworkspace.ProjectAnswer{
			Name:      proj.name,
			Pattern:   proj.pattern,
			Languages: proj.tooling,
		})

		more, err := promptAddAnother()
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
	}

	return projects, nil
}

type promptedProject struct {
	name    string
	pattern string
	tooling []string
}

func promptProject(index int, offer Offer) (promptedProject, error) {
	name := ""
	pattern := ""

	var tooling []string

	err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Project name").
				Description("A label for this project (e.g., backend, frontend, api).").
				Value(&name).
				Placeholder("backend").
				Validate(validateNotBlank("project name")),
			huh.NewInput().
				Title("Bazel pattern").
				Description("The Bazel target pattern to analyze (e.g., //server/..., //web/...).").
				Value(&pattern).
				Placeholder("//server/...").
				Validate(validatePattern),
		).Title(fmt.Sprintf("Project %d", index+1)),

		huh.NewGroup(
			huh.NewMultiSelect[string]().
				Title(fmt.Sprintf("Languages for project %d", index+1)).
				Description("Gavel will install aspects and tool binaries for each selected language.\nUse <space> to toggle, <enter> to confirm.").
				Options(languageOptions(offer)...).
				Value(&tooling).
				Validate(func(selected []string) error {
					if len(selected) == 0 {
						return fmt.Errorf("select at least one language")
					}
					return nil
				}),
		),
	).WithShowHelp(true).Run()
	if err != nil {
		return promptedProject{}, err
	}

	return promptedProject{name: name, pattern: pattern, tooling: tooling}, nil
}

func promptAddAnother() (bool, error) {
	addMore := false
	err := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title("Add another project?").
				Value(&addMore),
		),
	).WithShowHelp(true).Run()
	if err != nil {
		return false, err
	}
	return addMore, nil
}

func validateNotBlank(fieldName string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("%s is required", fieldName)
		}
		return nil
	}
}

func validatePattern(pattern string) error {
	if _, err := checkpattern.NewPattern(pattern); err != nil {
		return fmt.Errorf("bazel pattern: %w", err)
	}
	return nil
}
