package initworkspace

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
)

const architectureFileName = ".gavel/architecture.yml"

func (h *Handler) reapplyKeeping(ctx context.Context, command Command) (Result, error) {
	workspace := command.workspace
	data, perm, err := h.deps.Files.Read(command.source)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrUnreadableSource, command.source, err)
	}
	staged, discard, err := h.deps.Files.Stage(data)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s: %w", ErrUnreadableSource, command.source, err)
	}
	defer discard()
	loaded, err := h.load(ctx, workspace, staged, command.source)
	if err != nil {
		return Result{}, err
	}

	path, declared := h.declarationOf(workspace)
	if declared {
		if err := h.keepAsItIs(command, path, data); err != nil {
			return Result{}, err
		}
		if loaded, err = h.load(ctx, workspace, path, path); err != nil {
			return Result{}, err
		}
	} else if path, err = h.placeFor(command); err != nil {
		return Result{}, err
	}
	if err := h.refuseWritesOutside(workspace, path, declared); err != nil {
		return Result{}, err
	}
	return h.installFor(workspace, loaded, path, func() error {
		if declared {
			return nil
		}
		return h.deps.Files.Put(path, data, perm)
	})
}

func (h *Handler) places(workspace string) []string {
	return []string{
		filepath.Join(workspace, filepath.FromSlash(declaration.DefaultPath)),
		filepath.Join(workspace, rootDeclaration),
	}
}

func (h *Handler) declarationOf(workspace string) (string, bool) {
	for _, place := range h.places(workspace) {
		if h.deps.Files.Present(place) {
			return place, true
		}
	}
	return "", false
}

func (h *Handler) keepAsItIs(command Command, declaredAt string, given []byte) error {
	current, _, err := h.deps.Files.Read(declaredAt)
	if err != nil || !bytes.Equal(current, given) {
		return keptBecause(command, declaredAt, fmt.Sprintf("%s is not the same as it", command.source))
	}
	if !command.configGiven {
		return nil
	}
	named, _ := h.deps.Files.Locate(command.workspace, command.configPath)
	namedLanding, _ := h.deps.Files.Landing(named)
	declaredLanding, _ := h.deps.Files.Landing(declaredAt)
	if namedLanding != declaredLanding {
		return keptBecause(command, declaredAt, fmt.Sprintf("config names %s", shown(command.workspace, named)))
	}
	return nil
}

func keptBecause(command Command, declaredAt, reason string) error {
	where := shown(command.workspace, declaredAt)
	return fmt.Errorf("%w: %s declares this workspace and %s; nothing was changed: a person changes it, by editing %s or with gavel init --from", ErrDeclarationKept, where, reason, where)
}

func (h *Handler) placeFor(command Command) (string, error) {
	places := h.places(command.workspace)
	if !command.configGiven {
		return places[0], nil
	}
	named, _ := h.deps.Files.Locate(command.workspace, command.configPath)
	namedLanding, _ := h.deps.Files.Landing(named)
	for _, place := range places {
		if landing, _ := h.deps.Files.Landing(place); landing == namedLanding {
			return place, nil
		}
	}
	return "", fmt.Errorf("%w: %s is not one of %s; a declaration anywhere else is written by a person, with gavel init --from", ErrWrongPlace, shown(command.workspace, named), strings.Join(shownAll(command.workspace, places), " and "))
}

func shownAll(workspace string, paths []string) []string {
	shownPaths := make([]string, 0, len(paths))
	for _, path := range paths {
		shownPaths = append(shownPaths, shown(workspace, path))
	}
	return shownPaths
}

func (h *Handler) refuseWritesOutside(workspace, declarationPath string, declared bool) error {
	root, _ := h.deps.Files.Landing(workspace)
	writes := []string{filepath.Join(workspace, filepath.FromSlash(architectureFileName))}
	for _, relative := range h.deps.Installer.Writes(workspace) {
		writes = append(writes, filepath.Join(workspace, filepath.FromSlash(relative)))
	}
	if !declared {
		writes = append(writes, declarationPath)
	}
	for _, path := range writes {
		landing, _ := h.deps.Files.Landing(path)
		if !inside(root, landing) {
			return fmt.Errorf("%w: %s would be written at %s through a link, and gavel init --keep-declaration writes only inside the workspace", ErrOutsideWorkspace, shown(workspace, path), landing)
		}
	}
	return nil
}

func inside(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
