package initworkspace

import (
	"context"
	"io/fs"
	"iter"

	"github.com/usegavel/gavel/core/workspace/application/loaddeclaration"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/workspace/domain/valueobjects/declaration"
)

type DeclarationFile interface {
	Locate(workspace, explicit string) (path string, exists bool)
	Write(path string, declared declaration.Declaration) error
	Copy(source, path string) error
	Landing(path string) (real string, exists bool)
	Reads(path string) bool
	Present(path string) bool
	Read(path string) (data []byte, perm fs.FileMode, err error)
	Stage(data []byte) (path string, discard func(), err error)
	Put(path string, data []byte, perm fs.FileMode) error
}

type Loader interface {
	Execute(ctx context.Context, query loaddeclaration.Query) (loaddeclaration.Result, error)
}

type ArchitectureFile interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
	Write(workspace string, policy archpolicy.Policy) error
}

type FolderWalk interface {
	Folders() iter.Seq[string]
	Err() error
}

type WorkspaceFolders interface {
	Walk(workspace string) FolderWalk
}

type BazelInstaller interface {
	Install(workspace string, selection map[string][]string, bridges ...loaddeclaration.BridgeView) (modified map[string]bool, err error)
	Check(workspace string, selection map[string][]string, bridges ...loaddeclaration.BridgeView) error
	ModulesFor(workspace string, selection map[string][]string) ([]string, error)
	ModulesAtAnotherVersion(workspace string) ([]string, error)
	Writes(workspace string) []string
}

type ToolCatalog interface {
	loaddeclaration.KnownTools
	Catalog(selection map[string][]string) (aspects []string)
}

type Dependencies struct {
	Files        DeclarationFile
	Loader       Loader
	Rules        loaddeclaration.ProjectRules
	Architecture ArchitectureFile
	Folders      WorkspaceFolders
	Installer    BazelInstaller
	Catalog      ToolCatalog
}
