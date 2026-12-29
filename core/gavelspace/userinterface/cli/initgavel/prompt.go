package initgavel

import (
	"fmt"
	"io"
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
	offer  Offer
	input  io.Reader
	output io.Writer
}

type PromptsOption func(*Prompts)

func WithLineTerminal(input io.Reader, output io.Writer) PromptsOption {
	return func(p *Prompts) {
		p.input = input
		p.output = output
	}
}

func NewPrompts(offer Offer, options ...PromptsOption) *Prompts {
	if offer == nil {
		panic("initgavel: the offer of languages must not be nil")
	}
	prompts := &Prompts{offer: offer}
	for _, option := range options {
		option(prompts)
	}
	return prompts
}

func (p *Prompts) run(form *huh.Form) error {
	if p.input != nil {
		form = form.WithAccessible(true).WithInput(p.input).WithOutput(p.output)
	}
	if err := form.Run(); err != nil {
		return fmt.Errorf("run the form: %w", err)
	}
	return nil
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
	return p.promptProjectName(defaultName)
}

func (p *Prompts) Projects() ([]initworkspace.ProjectAnswer, error) { return p.promptProjects() }

func (p *Prompts) promptProjectName(defaultName string) (string, error) {
	name := defaultName
	err := p.run(huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Project name").
				Description("Identifies this workspace in Gavel reports and the dashboard.").
				Value(&name).
				Placeholder(defaultName).
				Validate(validateNotBlank("project name")),
		),
	).WithShowHelp(true))
	if err != nil {
		return "", fmt.Errorf("ask for the project name: %w", err)
	}
	if name == "" {
		name = defaultName
	}
	return name, nil
}

func (p *Prompts) promptProjects() ([]initworkspace.ProjectAnswer, error) {
	var projects []initworkspace.ProjectAnswer

	for i := 0; ; i++ {
		proj, err := p.promptProject(i)
		if err != nil {
			return nil, err
		}
		projects = append(projects, initworkspace.ProjectAnswer{
			Name:      proj.name,
			Pattern:   proj.pattern,
			Languages: proj.tooling,
		})

		more, err := p.promptAddAnother()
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

func (p *Prompts) promptProject(index int) (promptedProject, error) {
	name := ""
	pattern := ""

	var tooling []string

	err := p.run(huh.NewForm(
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
				Options(languageOptions(p.offer)...).
				Value(&tooling).
				Validate(func(selected []string) error {
					if len(selected) == 0 {
						return fmt.Errorf("select at least one language")
					}
					return nil
				}),
		),
	).WithShowHelp(true))
	if err != nil {
		return promptedProject{}, fmt.Errorf("ask for the project: %w", err)
	}

	return promptedProject{name: name, pattern: pattern, tooling: tooling}, nil
}

func (p *Prompts) promptAddAnother() (bool, error) {
	addMore := false
	err := p.run(huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title("Add another project?").
				Value(&addMore),
		),
	).WithShowHelp(true))
	if err != nil {
		return false, fmt.Errorf("ask whether to add another project: %w", err)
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
