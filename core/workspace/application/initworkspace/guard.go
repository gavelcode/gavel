package initworkspace

import (
	"fmt"
	"path/filepath"
)

const rootDeclaration = "gavel.yaml"

func (h *Handler) refuseToReplaceWhatIsNotADeclaration(workspace, path string) error {
	landing, exists := h.deps.Files.Landing(path)
	if !exists || filepath.Base(path) == rootDeclaration || h.deps.Files.Reads(landing) {
		return nil
	}
	return fmt.Errorf("%w: %s would be replaced, and gavel init does not replace a file that is not a declaration: name a gavel.yaml in --config, or leave --config out", ErrNotADeclaration, shown(workspace, landing))
}
