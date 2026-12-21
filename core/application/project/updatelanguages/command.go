package updatelanguages

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/domain/project/valueobjects/language"
)

type Command struct {
	tenantID  string
	projectID string
	languages []language.Language
}

func NewCommand(tenantID, projectID string, languages []string) (Command, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	if strings.TrimSpace(projectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	parsed, err := parseLanguages(languages)
	if err != nil {
		return Command{}, err
	}
	return Command{
		tenantID:  tenantID,
		projectID: projectID,
		languages: parsed,
	}, nil
}

func (c Command) TenantID() string { return c.tenantID }

func parseLanguages(names []string) ([]language.Language, error) {
	parsed := make([]language.Language, 0, len(names))
	for i, name := range names {
		lang, err := language.NewLanguage(name)
		if err != nil {
			return nil, fmt.Errorf("%w: languages[%d]: %s", ErrInvalidCommand, i, err.Error())
		}
		parsed = append(parsed, lang)
	}
	return parsed, nil
}

func (c Command) ProjectID() string { return c.projectID }

func (c Command) Languages() []language.Language {
	copied := make([]language.Language, len(c.languages))
	copy(copied, c.languages)
	return copied
}
