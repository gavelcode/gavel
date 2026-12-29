package loadgavelspace

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/declaration"
)

func Explain(workspace, configPath string, err error) (string, bool) {
	var declared *DeclarationError
	isDeclaration := errors.As(err, &declared)
	missing := errors.Is(err, fs.ErrNotExist)
	if !isDeclaration && !missing {
		return "", false
	}
	shown := DeclarationPath(workspace, configPath, err)
	if missing {
		return shown + " not found: this workspace is not declared; run " + CreateCommand(shown) + " to create it", true
	}
	return shown + " cannot be used: " + Reason(err), true
}

func DeclarationPath(workspace, configPath string, err error) string {
	path := configPath
	var declared *DeclarationError
	if errors.As(err, &declared) {
		path = declared.Path()
	}
	if path == "" {
		return declaration.DefaultPath
	}
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	relative, relErr := filepath.Rel(workspace, path)
	if relErr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(relative)
}

func CreateCommand(declared string) string {
	if declared == declaration.DefaultPath {
		return "gavel init"
	}
	return "gavel init --config=" + declared
}

func ReapplyCommand(declared string) string {
	if declared == declaration.DefaultPath {
		return "gavel init --from=" + declared
	}
	return "gavel init --from=" + declared + " --config=" + declared
}

func Reason(err error) string {
	var declared *DeclarationError
	if errors.As(err, &declared) {
		err = declared
	}
	reason := err.Error()
	sentinel := ErrInvalidDeclaration.Error() + ": "
	for strings.HasPrefix(reason, sentinel) {
		reason = strings.TrimPrefix(reason, sentinel)
	}
	return reason
}
