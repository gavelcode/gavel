package archconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
)

type PolicyLoader struct{}

func NewPolicyLoader() *PolicyLoader {
	return &PolicyLoader{}
}

func (l *PolicyLoader) LoadPolicy(workspace string) (archpolicy.Policy, error) {
	configPath := filepath.Join(workspace, ".gavel", "architecture.yml")
	policy, err := ParseFile(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		return archpolicy.Policy{}, fmt.Errorf("%s: %w", configPath, loadgavelspace.ErrNoArchPolicy)
	}
	return policy, err
}

func (l *PolicyLoader) VerifyArchitecture(workspace string) string {
	_, err := l.LoadPolicy(workspace)
	switch {
	case err == nil, errors.Is(err, loadgavelspace.ErrNoArchPolicy):
		return ""
	default:
		return err.Error()
	}
}
