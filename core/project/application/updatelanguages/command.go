package updatelanguages

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/reviseproject"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
)

type Command struct {
	tenantID  tenant.TenantID
	target    reviseproject.Target
	languages []language.Language
}

func NewCommand(rawTenantID, rawProjectID string, languages []string) (Command, error) {
	if strings.TrimSpace(rawProjectID) == "" {
		return Command{}, fmt.Errorf("%w: projectID must not be empty", ErrInvalidCommand)
	}
	projectID, err := valueobjects.ParseProjectID(rawProjectID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: project id: %w", ErrInvalidCommand, err)
	}
	return newCommand(rawTenantID, reviseproject.ByID(projectID), languages)
}

func NewCommandByKey(rawTenantID, rawProjectKey string, languages []string) (Command, error) {
	if strings.TrimSpace(rawProjectKey) == "" {
		return Command{}, fmt.Errorf("%w: project key must not be empty", ErrInvalidCommand)
	}
	projectTarget, err := reviseproject.ByKeyText(rawProjectKey)
	if err != nil {
		return Command{}, fmt.Errorf("read the project key of the command: %w", err)
	}
	return newCommand(rawTenantID, projectTarget, languages)
}

func newCommand(rawTenantID string, projectTarget reviseproject.Target, languages []string) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	parsed, err := parseLanguages(languages)
	if err != nil {
		return Command{}, err
	}
	return Command{
		tenantID:  tenantID,
		target:    projectTarget,
		languages: parsed,
	}, nil
}

func (c Command) TenantID() tenant.TenantID { return c.tenantID }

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

func (c Command) ProjectID() valueobjects.ProjectID { return c.target.ID() }

func (c Command) ProjectKey() valueobjects.Key { return c.target.Key() }

func (c Command) Target() reviseproject.Target { return c.target }

func (c Command) Languages() []language.Language {
	copied := make([]language.Language, len(c.languages))
	copy(copied, c.languages)
	return copied
}
