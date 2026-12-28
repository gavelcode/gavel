package archconfig

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/gavelspace/infrastructure/workspacefolders"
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
	if err != nil {
		return archpolicy.Policy{}, err
	}
	walk := workspacefolders.In(workspace)
	applied, err := policy.AppliedTo(walk.Folders())
	if err != nil {
		if walkErr := walk.Err(); walkErr != nil {
			return archpolicy.Policy{}, fmt.Errorf("check the layers against the folders of the repository: %w", walkErr)
		}
		return archpolicy.Policy{}, fmt.Errorf("%w: correct the pattern or take the layer out", err)
	}
	if len(applied.LibraryLayers()) > 0 && walk.Err() != nil {
		return archpolicy.Policy{}, fmt.Errorf("check the layers against the folders of the repository: %w", walk.Err())
	}
	return applied, nil
}

func (l *PolicyLoader) Write(workspace string, policy archpolicy.Policy) error {
	return Write(workspace, policy)
}
